package content

import (
	"math"
	"strings"
)

const (
	// WordsPerMinute is the reading speed for dense/technical content
	// Lower than casual reading (200-250) to account for re-reading,
	// processing technical concepts, and following wiki-links
	WordsPerMinute = 150
	// SecondsPerImage is time spent viewing informative images (12 seconds)
	SecondsPerImage = 12
)

// CountWords uses the same word boundaries as search, without truncation.
func CountWords(htmlContent string) int {
	text, _ := renderedContent(htmlContent)
	return len(strings.Fields(text))
}

// CountImages counts rendered images outside diagram source.
func CountImages(htmlContent string) int {
	_, images := renderedContent(htmlContent)
	return images
}

// UpdateReadingTime counts the rendered prose and images in one pass.
func (p *Page) UpdateReadingTime() {
	text, images := renderedContent(p.HTMLContent)
	p.WordCount = len(strings.Fields(text))
	p.ImageCount = images
	p.ReadingTime = CalculateReadingTime(p.WordCount, images)
	if p.ReadingTimeOverride != nil {
		p.ReadingTime = *p.ReadingTimeOverride
	}
}

// CalculateReadingTime returns estimated reading time in minutes
// Formula: ceil((words / 150) + (images × 0.2))
// Minimum return value is 1 minute
func CalculateReadingTime(wordCount, imageCount int) int {
	// Time for words (in minutes)
	wordMinutes := float64(wordCount) / float64(WordsPerMinute)

	// Time for images (12 seconds = 0.2 minutes per image)
	imageMinutes := float64(imageCount) * float64(SecondsPerImage) / 60.0

	// Total time, rounded up
	total := int(math.Ceil(wordMinutes + imageMinutes))

	// Minimum 1 minute
	if total < 1 {
		return 1
	}
	return total
}
