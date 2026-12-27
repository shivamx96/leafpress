package content

import (
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/renderer"
	"github.com/yuin/goldmark/util"
)

var (
	videoTimePattern = regexp.MustCompile(`^([0-9]+h)?([0-9]+m)?([0-9]+s)?$`)
	kindYouTube      = ast.NewNodeKind("YouTube")
	videoIDPattern   = regexp.MustCompile(`^[a-zA-Z0-9_-]+$`)
)

type youTubeEmbed struct {
	ast.BaseBlock
	src string
}

func (v *youTubeEmbed) Kind() ast.NodeKind            { return kindYouTube }
func (v *youTubeEmbed) Dump(source []byte, level int) { ast.DumpHelper(v, source, level, nil, nil) }

// Only a standalone autolink requests a player. Once rendered, a labeled
// Markdown link can be indistinguishable from an autolink with the same URL.
func markYouTubeEmbeds(document ast.Node, source []byte) {
	var links []*ast.AutoLink
	_ = ast.Walk(document, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if p, ok := n.(*ast.Paragraph); entering && ok && p.ChildCount() == 1 {
			if link, ok := p.FirstChild().(*ast.AutoLink); ok {
				links = append(links, link)
			}
		}
		return ast.WalkContinue, nil
	})
	for _, link := range links {
		if src := youTubeSource(string(link.URL(source))); src != "" {
			p := link.Parent()
			p.Parent().ReplaceChild(p.Parent(), p, &youTubeEmbed{src: src})
		}
	}
}

func youTubeSource(raw string) string {
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.User != nil {
		return ""
	}
	var id string
	switch strings.TrimPrefix(strings.ToLower(u.Host), "www.") {
	case "youtube.com":
		if u.Path == "/watch" {
			id = u.Query().Get("v")
		}
	case "youtu.be":
		id = strings.TrimSuffix(strings.TrimPrefix(u.Path, "/"), "/")
	}
	if !videoIDPattern.MatchString(id) {
		return ""
	}
	src := "https://www.youtube-nocookie.com/embed/" + id
	query := u.Query()
	fragment, _ := url.ParseQuery(u.Fragment)
	for _, raw := range []string{query.Get("start"), query.Get("t"), fragment.Get("t")} {
		if seconds := videoStart(raw); seconds > 0 {
			return src + "?start=" + strconv.FormatInt(seconds, 10)
		}
	}
	return src
}

// videoStart accepts integer seconds or YouTube's compact hour/minute/
// second notation. Only the resulting number is forwarded to the player.
func videoStart(value string) int64 {
	if value == "" {
		return 0
	}
	if seconds, err := strconv.ParseUint(value, 10, 31); err == nil {
		return int64(seconds)
	}
	if !videoTimePattern.MatchString(value) {
		return 0
	}
	d, err := time.ParseDuration(value)
	if err != nil {
		return 0
	}
	return int64(d / time.Second)
}

type youTubeRenderer struct{}

func (youTubeRenderer) RegisterFuncs(reg renderer.NodeRendererFuncRegisterer) {
	reg.Register(kindYouTube, func(w util.BufWriter, _ []byte, n ast.Node, entering bool) (ast.WalkStatus, error) {
		if entering {
			_, _ = w.WriteString(`<div class="lp-video"><iframe src="` + n.(*youTubeEmbed).src + `" title="YouTube video player" frameborder="0" allowfullscreen allow="accelerometer; autoplay; clipboard-write; encrypted-media; gyroscope; picture-in-picture"></iframe></div>` + "\n")
		}
		return ast.WalkContinue, nil
	})
}
