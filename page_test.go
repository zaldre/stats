package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func samplePage() PageData {
	return PageData{
		PlexURL:        "https://app.plex.tv",
		UptimeImageURL: "https://example.invalid/button.png",
		MediaSize:      "46.54 TB",
		DownloadSize:   "1.21 GB",
		Maintenance:    "",
		Uploaded:       "19.53 TB (42.0%)",
		Remaining:      "27.02 TB (58.0%)",
		Share:          42,
		ShareKnown:     true,
	}
}

// cssBlock returns the body of the rule introduced by selector.
func cssBlock(t *testing.T, html, selector string) string {
	t.Helper()

	start := strings.Index(html, selector+" {")
	require.GreaterOrEqual(t, start, 0, "no rule for %s", selector)

	end := strings.Index(html[start:], "}")
	require.Greater(t, end, 0, "unterminated rule for %s", selector)

	return html[start : start+end]
}

func TestThemesAreDistinct(t *testing.T) {
	require.Len(t, Themes, 5, "the picker is documented as offering five themes")

	seen := map[string]bool{}
	for _, theme := range Themes {
		assert.NotEmpty(t, theme.Label)
		assert.False(t, seen[theme.Value], "duplicate theme %s", theme.Value)
		seen[theme.Value] = true
	}
	assert.True(t, seen["plex"], "the original look must remain on offer")
}

func TestRenderPage(t *testing.T) {
	html, err := RenderPage(samplePage())
	require.NoError(t, err)

	t.Run("renders every figure", func(t *testing.T) {
		assert.Contains(t, html, "19.53 TB</span> of <span class=\"fig\">46.54 TB</span> is in the cloud.")
		assert.Contains(t, html, "<dt>In the cloud</dt>")
		assert.Contains(t, html, "<dd>19.53 TB <small>42.0%</small></dd>")
		assert.Contains(t, html, "<dd>27.02 TB <small>58.0%</small></dd>")
		assert.Contains(t, html, "<dd>1.21 GB</dd>")
	})

	t.Run("draws the shelf from the share", func(t *testing.T) {
		assert.Equal(t, slatCount, strings.Count(html, "<i "))
		assert.Equal(t, 21, strings.Count(html, `<i class="moved"`))
		assert.Contains(t, html, `aria-label="42.0% of the library uploaded"`)
	})

	t.Run("an empty maintenance notice is not rendered", func(t *testing.T) {
		assert.NotContains(t, html, `<section class="notice">`)
	})

	t.Run("links the favicon", func(t *testing.T) {
		assert.Contains(t, html, `<link rel="icon" href="favicon.ico"`)
	})

	t.Run("ships every theme in the picker", func(t *testing.T) {
		assert.Contains(t, html, "@media (prefers-color-scheme: light)")
		for _, theme := range Themes {
			assert.Contains(t, html, `:root[data-theme="`+theme.Value+`"]`,
				"palette for %s", theme.Value)
			assert.Contains(t, html, `<option value="`+theme.Value+`">`+theme.Label+`</option>`,
				"picker entry for %s", theme.Value)
		}
	})

	t.Run("every theme defines the whole palette", func(t *testing.T) {
		// A palette missing a property inherits it from :root, which silently
		// leaves one Plex colour stranded in an otherwise different theme.
		properties := []string{
			"--page-bg", "--text", "--muted", "--moved", "--waiting", "--rule",
			"--button-bg", "--button-bg-hover", "--button-text", "--focus",
		}
		for _, theme := range Themes {
			block := cssBlock(t, html, `:root[data-theme="`+theme.Value+`"]`)
			for _, property := range properties {
				assert.Contains(t, block, property+":", "%s is missing %s", theme.Value, property)
			}
			assert.Contains(t, block, "color-scheme:", "%s is missing color-scheme", theme.Value)
		}
	})

	t.Run("an explicit choice overrides the system preference", func(t *testing.T) {
		// Without the :not(), a system-light reader who picked a dark theme
		// would still get the light palette from the media query.
		assert.Contains(t, html, ":root:not([data-theme])")
		// The explicit blocks tie with the media query on specificity, so they
		// have to come after it in source order to win.
		assert.Greater(t, strings.Index(html, `:root[data-theme="plex"]`),
			strings.Index(html, "@media (prefers-color-scheme: light)"))
	})

	t.Run("offers an Auto option alongside the named themes", func(t *testing.T) {
		assert.Contains(t, html, `<option value="auto">Auto</option>`)
	})

	t.Run("the picker starts hidden", func(t *testing.T) {
		// Hidden until the script unhides it, so a reader without JavaScript is
		// not shown a dead control.
		assert.Contains(t, html, `id="theme-picker" for="theme-select" hidden`)
		assert.Contains(t, html, "picker.hidden = false")
	})

	t.Run("applies a stored choice before the body renders", func(t *testing.T) {
		head := html[:strings.Index(html, "</head>")]
		assert.Contains(t, head, "localStorage.getItem('theme')")
		assert.Contains(t, head, "setAttribute('data-theme', stored)")
	})

	t.Run("storage access is guarded", func(t *testing.T) {
		// Blocked storage throws on access rather than returning null, so both
		// the read and the write have to sit inside a try.
		assert.GreaterOrEqual(t, strings.Count(html, "try {"), 2)
		assert.GreaterOrEqual(t, strings.Count(html, "catch (error)"), 2)
	})

	t.Run("no hard-coded colours survive outside the palette", func(t *testing.T) {
		body := html[strings.Index(html, "body {"):]
		assert.Contains(t, body, "background-color: var(--page-bg)")
		assert.Contains(t, body, "color: var(--text)")
	})
}

func TestRenderPageEscapesMaintenanceNotice(t *testing.T) {
	page := samplePage()
	// Operator-supplied free text on an internet-facing page.
	page.Maintenance = `<script>alert("x")</script>`

	html, err := RenderPage(page)
	require.NoError(t, err)

	assert.NotContains(t, html, "<script>alert")
	assert.Contains(t, html, "&lt;script&gt;")
}

func TestRenderPageShowsMaintenanceNotice(t *testing.T) {
	page := samplePage()
	page.Maintenance = "Offline on Saturday."

	html, err := RenderPage(page)
	require.NoError(t, err)

	assert.Contains(t, html, `<section class="notice">`)
	assert.Contains(t, html, "<p>Offline on Saturday.</p>")
}

func TestRenderPageWithoutMeasurement(t *testing.T) {
	page := samplePage()
	page.ShareKnown = false
	page.MediaSize, page.Uploaded, page.Remaining = Unavailable, Unavailable, Unavailable

	html, err := RenderPage(page)
	require.NoError(t, err)

	assert.Contains(t, html, "Upload progress is unavailable.")
	assert.NotContains(t, html, `class="shelf"`)
}

func TestRenderPageFlagsStaleFigures(t *testing.T) {
	page := samplePage()
	page.Uploaded = "19.53 TB (42.0%, as of 2 Jan 15:04)"

	html, err := RenderPage(page)
	require.NoError(t, err)

	assert.Contains(t, html, "from 2 Jan 15:04")
	assert.Contains(t, html, "<dd>19.53 TB <small>42.0%</small></dd>")
}

func TestShelfOf(t *testing.T) {
	moved := func(share float64) int {
		count := 0
		for _, slat := range shelfOf(share) {
			if slat.Moved {
				count++
			}
		}
		return count
	}
	assert.Equal(t, 0, moved(0))
	assert.Equal(t, 25, moved(50))
	assert.Equal(t, slatCount, moved(100))
}

func TestWriteFavicon(t *testing.T) {
	path := filepath.Join(t.TempDir(), "favicon.ico")
	require.NoError(t, WriteFavicon(path))

	written, err := os.ReadFile(path)
	require.NoError(t, err)

	assert.NotEmpty(t, written)
	// ICO header: reserved 0, type 1 (icon).
	assert.Equal(t, []byte{0x00, 0x00, 0x01, 0x00}, written[:4])
	assert.Equal(t, faviconICO, written)
}
