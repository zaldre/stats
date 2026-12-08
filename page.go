package main

import (
	_ "embed"
	"fmt"
	"html/template"
	"os"
	"strings"
)

// The icon is compiled in so the page and its favicon always ship together;
// there is no build step that could deploy one without the other.
//
//go:embed favicon.ico
var faviconICO []byte

// Themes are the palettes the reader can pick between, in the order the picker
// offers them. The value is the data-theme attribute; the label is what the
// reader sees.
//
// Plex is the page's original look and stays the default. Auto is not in this
// list because it is the absence of a choice rather than a palette of its own:
// it resolves to Plex or Light from the system preference.
var Themes = []struct {
	Value string
	Label string
}{
	{"plex", "Plex"},
	{"light", "Light"},
	{"nord", "Nord"},
	{"dracula", "Dracula"},
	{"solarized", "Solarized"},
}

// PageData is everything the template renders. Values are pre-formatted
// strings: the template decides layout, not units.
type PageData struct {
	PlexURL        string
	UptimeImageURL string
	MediaSize      string
	DownloadSize   string
	Maintenance    string
	Uploaded       string
	Remaining      string

	// Share is the uploaded part of the library as a percentage, which the
	// picture of the shelf needs as a number rather than as text. ShareKnown is
	// false when there is no usable measurement to draw.
	Share      float64
	ShareKnown bool
}

// figure is one pre-formatted figure split into the parts the page sets
// separately: "19.53 TB (42.0%, as of 2 Jan 15:04)".
type figure struct {
	Size    string
	Percent string
	AsOf    string
}

// splitFigure takes apart the strings DescribeCloudProgress produces, so the
// layout can give each part its own weight without the collector changing.
func splitFigure(text string) figure {
	size, rest, found := strings.Cut(text, " (")
	if !found {
		return figure{Size: text}
	}
	parts := strings.Split(strings.TrimSuffix(rest, ")"), ", ")
	result := figure{Size: size}
	for _, part := range parts {
		if strings.HasPrefix(part, "as of ") {
			result.AsOf = strings.TrimPrefix(part, "as of ")
		} else {
			result.Percent = part
		}
	}
	return result
}

// slat is one case on the shelf.
type slat struct {
	Moved  bool
	Height int
}

const slatCount = 50

// shelfOf lays the library out as slatCount cases, the first share percent of
// them filled. The heights follow a fixed pattern so the page is the same
// from one run to the next.
func shelfOf(share float64) []slat {
	filled := int(share/100*slatCount + 0.5)
	slats := make([]slat, slatCount)
	for index := range slats {
		slats[index] = slat{Moved: index < filled, Height: 62 + (index*index*7+index*11)%39}
	}
	return slats
}

// uploadView is the cloud figures laid out for the template; it is nil when
// there is nothing trustworthy to show.
type uploadView struct {
	Total, Uploaded, Remaining figure
	Share                      string
	Slats                      []slat
	AsOf                       string
}

// templateData is what actually reaches the template: the page figures plus the
// theme list, which is fixed rather than collected.
type templateData struct {
	PageData
	Upload *uploadView
	Themes []struct {
		Value string
		Label string
	}
}

func newUploadView(data PageData) *uploadView {
	if !data.ShareKnown {
		return nil
	}
	view := &uploadView{
		Total:     splitFigure(data.MediaSize),
		Uploaded:  splitFigure(data.Uploaded),
		Remaining: splitFigure(data.Remaining),
		Share:     fmt.Sprintf("%.1f", data.Share),
		Slats:     shelfOf(data.Share),
	}
	view.AsOf = view.Uploaded.AsOf
	return view
}

// html/template escapes every field on the way out. The maintenance notice is
// operator-supplied free text on an internet-facing page, and the previous
// Sprintf-based build would have let a stray angle bracket break the markup.
var pageTemplate = template.Must(template.New("stats").Parse(`<!DOCTYPE html>
<html lang="en">
<head>
    <meta charset="UTF-8">
    <meta name="viewport" content="width=device-width, initial-scale=1.0">
    <title>Server Statistics</title>
    <link rel="icon" href="favicon.ico" sizes="any">
    <script>
        // Runs before the body renders so a stored choice never flashes another
        // theme on the way in.
        (function () {
            try {
                var stored = localStorage.getItem('theme');
                if (stored && stored !== 'auto') {
                    document.documentElement.setAttribute('data-theme', stored);
                }
            } catch (error) {
                // Storage can be blocked outright in a private window. Falling
                // through leaves the system preference in charge, which is the
                // right default anyway.
            }
        })();
    </script>
    <style>
        /* Every palette sets the same custom properties; nothing below this
           block refers to a literal colour.
             --page-bg   the page itself, there are no panels
             --text      body text and the large figures
             --muted     labels and secondary figures
             --moved     the shelf slats already in the cloud
             --waiting   the slats still to upload
             --rule      hairlines between records
             --button-*  the Plex link
             --focus     keyboard focus ring
           Plex, the page's original look, is the default and so lives on bare
           :root. */
        :root {
            color-scheme: dark;
            --page-bg: #1b1e23;
            --text: #eeebe4;
            --muted: #a9adb4;
            --moved: #e5a00d;
            --waiting: #3b4049;
            --rule: #3a3f48;
            --button-bg: #e5a00d;
            --button-bg-hover: #f5b025;
            --button-text: #1b1e23;
            --focus: #f5b025;
        }

        /* With no explicit choice, a reader whose system asks for light gets the
           light palette. The :not() guard is what lets an explicit pick of a
           dark theme survive on a light system. */
        @media (prefers-color-scheme: light) {
            :root:not([data-theme]) {
                color-scheme: light;
                --page-bg: #f6f6f3;
                --text: #1c2026;
                --muted: #565d68;
                --moved: #2457a6;
                --waiting: #cfd4da;
                --rule: #d5d8dc;
                --button-bg: #2457a6;
                --button-bg-hover: #1b4585;
                --button-text: #ffffff;
                --focus: #2457a6;
            }
        }

        /* Explicit choices. These come last so they win the cascade against the
           media query above, which they tie with on specificity. */
        :root[data-theme="plex"] {
            color-scheme: dark;
            --page-bg: #1b1e23;
            --text: #eeebe4;
            --muted: #a9adb4;
            --moved: #e5a00d;
            --waiting: #3b4049;
            --rule: #3a3f48;
            --button-bg: #e5a00d;
            --button-bg-hover: #f5b025;
            --button-text: #1b1e23;
            --focus: #f5b025;
        }

        :root[data-theme="light"] {
            color-scheme: light;
            --page-bg: #f6f6f3;
            --text: #1c2026;
            --muted: #565d68;
            --moved: #2457a6;
            --waiting: #cfd4da;
            --rule: #d5d8dc;
            --button-bg: #2457a6;
            --button-bg-hover: #1b4585;
            --button-text: #ffffff;
            --focus: #2457a6;
        }

        :root[data-theme="nord"] {
            color-scheme: dark;
            --page-bg: #2e3440;
            --text: #eceff4;
            --muted: #a8b1c2;
            --moved: #88c0d0;
            --waiting: #434c5e;
            --rule: #4c566a;
            --button-bg: #88c0d0;
            --button-bg-hover: #8fbcbb;
            --button-text: #2e3440;
            --focus: #88c0d0;
        }

        :root[data-theme="dracula"] {
            color-scheme: dark;
            --page-bg: #282a36;
            --text: #f8f8f2;
            --muted: #b4b9d6;
            --moved: #ff79c6;
            --waiting: #44475a;
            --rule: #4d5170;
            --button-bg: #bd93f9;
            --button-bg-hover: #d0aeff;
            --button-text: #282a36;
            --focus: #bd93f9;
        }

        :root[data-theme="solarized"] {
            color-scheme: light;
            --page-bg: #fdf6e3;
            --text: #3d555c;
            --muted: #576e75;
            --moved: #1b74b3;
            --waiting: #e6dfc8;
            --rule: #e3dcc6;
            --button-bg: #1f6fa8;
            --button-bg-hover: #195c8c;
            --button-text: #fdf6e3;
            --focus: #1f6fa8;
        }

        * {
            box-sizing: border-box;
        }

        body {
            margin: 0;
            padding: 1.5rem clamp(1rem, 5vw, 2rem) 4rem;
            font-family: system-ui, -apple-system, 'Segoe UI', Roboto, sans-serif;
            line-height: 1.55;
            background-color: var(--page-bg);
            color: var(--text);
        }

        main {
            max-width: 44rem;
            margin: 0 auto;
        }

        header {
            display: flex;
            flex-wrap: wrap;
            align-items: center;
            justify-content: space-between;
            gap: 0.75rem 1rem;
        }

        a:focus-visible,
        select:focus-visible {
            outline: 3px solid var(--focus);
            outline-offset: 3px;
        }

        .plex-link {
            display: inline-block;
            background: var(--button-bg);
            color: var(--button-text);
            text-decoration: none;
            font-weight: 600;
            padding: 0.6rem 1.15rem;
            border-radius: 4px;
        }

        .plex-link:hover {
            background: var(--button-bg-hover);
        }

        .theme-picker {
            display: inline-flex;
            align-items: center;
            gap: 0.5rem;
            font-size: 0.875rem;
            color: var(--muted);
        }

        .theme-picker[hidden] {
            display: none;
        }

        .theme-picker select {
            background: transparent;
            color: var(--text);
            border: 1px solid var(--rule);
            border-radius: 4px;
            padding: 0.4rem 0.5rem;
            font: inherit;
            cursor: pointer;
        }

        .notice {
            margin: 2.5rem 0 0;
            padding: 0.25rem 0 0.25rem 1rem;
            border-left: 4px solid var(--moved);
            overflow-wrap: anywhere;
        }

        .notice h2 {
            margin: 0;
            font-size: 0.875rem;
            font-weight: 600;
            color: var(--muted);
        }

        .notice p {
            margin: 0;
        }

        /* The hero is a sentence, set large in a book face, and the shelf under
           it is the picture of the same fact. */
        h1 {
            margin: 3rem 0 0;
            font-family: 'Iowan Old Style', 'Palatino Linotype', Palatino, 'Book Antiqua', Georgia, serif;
            font-size: clamp(2rem, 7.5vw, 3.5rem);
            font-weight: 600;
            line-height: 1.08;
            letter-spacing: -0.015em;
            text-wrap: balance;
        }

        .fig {
            white-space: nowrap;
        }

        .notice + h1 {
            margin-top: 2rem;
        }

        /* A shelf of fifty cases, each one fiftieth of the library. The ones
           already in the cloud are filled; heights vary only so it reads as
           a shelf, and carry no data. */
        .shelf {
            display: flex;
            align-items: flex-end;
            gap: 2px;
            height: 9rem;
            margin: 2rem 0 1rem;
            padding: 0;
            border-bottom: 4px solid var(--muted);
            animation: shelve 1.1s cubic-bezier(0.2, 0.7, 0.2, 1) both;
        }

        .shelf i {
            flex: 1 1 0;
            min-width: 0;
            background: var(--waiting);
            border-radius: 2px 2px 0 0;
        }

        .shelf i.moved {
            background: var(--moved);
        }

        @keyframes shelve {
            from {
                clip-path: inset(0 100% 0 0);
            }
            to {
                clip-path: inset(0 0 0 0);
            }
        }

        .split {
            display: flex;
            justify-content: space-between;
            gap: 1rem;
            margin: 0;
        }

        .split > div {
            display: grid;
            gap: 0.1rem;
        }

        .split > div:last-child {
            text-align: right;
        }

        dt {
            color: var(--muted);
            font-size: 0.9375rem;
        }

        dd {
            margin: 0;
            font-size: 1.375rem;
            font-weight: 600;
            font-variant-numeric: tabular-nums;
        }

        dd small {
            font-size: 0.9375rem;
            font-weight: 400;
            color: var(--muted);
        }

        .asof {
            margin: 0.75rem 0 0;
            color: var(--muted);
            font-size: 0.9375rem;
        }

        .records {
            margin: 3rem 0 0;
            border-top: 1px solid var(--rule);
        }

        .records > div {
            display: flex;
            justify-content: space-between;
            align-items: baseline;
            gap: 1rem;
            padding: 0.85rem 0;
            border-bottom: 1px solid var(--rule);
        }

        .records dd {
            font-size: 1.0625rem;
            text-align: right;
        }

        footer {
            margin-top: 2.5rem;
            color: var(--muted);
            font-size: 0.9375rem;
        }

        footer p {
            margin: 0 0 0.5rem;
        }

        footer img {
            display: block;
            max-width: 100%;
            height: auto;
            border-radius: 3px;
        }

        @media (max-width: 480px) {
            h1 {
                margin-top: 2rem;
            }

            .shelf {
                height: 6.5rem;
                gap: 1px;
            }

            dd {
                font-size: 1.1875rem;
            }
        }

        @media (prefers-reduced-motion: reduce) {
            .shelf {
                animation: none;
            }
        }
    </style>
</head>
<body>
    <main>
        <header>
            <a href="{{ .PlexURL }}" class="plex-link">Watch on Plex</a>
            <label class="theme-picker" id="theme-picker" for="theme-select" hidden>
                Theme
                <select id="theme-select">
                    <option value="auto">Auto</option>
                    {{- range .Themes }}
                    <option value="{{ .Value }}">{{ .Label }}</option>
                    {{- end }}
                </select>
            </label>
        </header>
        {{- if .Maintenance }}
        <section class="notice">
            <h2>Maintenance</h2>
            <p>{{ .Maintenance }}</p>
        </section>
        {{- end }}
        {{- with .Upload }}
        <h1><span class="fig">{{ .Uploaded.Size }}</span> of <span class="fig">{{ .Total.Size }}</span> is in the cloud.</h1>
        <div class="shelf" role="img" aria-label="{{ .Uploaded.Percent }} of the library uploaded">{{ range .Slats }}<i{{ if .Moved }} class="moved"{{ end }} style="height: {{ .Height }}%"></i>{{ end }}</div>
        <dl class="split">
            <div>
                <dt>In the cloud</dt>
                <dd>{{ .Uploaded.Size }} <small>{{ .Uploaded.Percent }}</small></dd>
            </div>
            <div>
                <dt>Still to upload</dt>
                <dd>{{ .Remaining.Size }} <small>{{ .Remaining.Percent }}</small></dd>
            </div>
        </dl>
        {{- if .AsOf }}
        <p class="asof">These figures are from {{ .AsOf }} and have not refreshed since.</p>
        {{- end }}
        {{- else }}
        <h1>Upload progress is unavailable.</h1>
        {{- end }}
        <dl class="records">
            <div>
                <dt>Download queue</dt>
                <dd>{{ .DownloadSize }}</dd>
            </div>
        </dl>
        <footer>
            <p>Server uptime, last 30 days</p>
            <img src="{{ .UptimeImageURL }}" alt="Server status">
        </footer>
    </main>
    <script>
        (function () {
            var root = document.documentElement;
            var picker = document.getElementById('theme-picker');
            var select = document.getElementById('theme-select');

            function apply(theme) {
                if (theme === 'auto') {
                    root.removeAttribute('data-theme');
                } else {
                    root.setAttribute('data-theme', theme);
                }

                try {
                    if (theme === 'auto') {
                        localStorage.removeItem('theme');
                    } else {
                        localStorage.setItem('theme', theme);
                    }
                } catch (error) {
                    // The choice still applies to this page view; it just will
                    // not survive a reload.
                }
            }

            // Reflect whatever the pre-paint script settled on. Reading the
            // attribute rather than storage keeps the two in step even when
            // storage is unavailable.
            var active = root.getAttribute('data-theme') || 'auto';
            // A stored theme this build no longer ships would leave the select
            // blank, so fall back rather than show an empty control.
            select.value = active;
            if (!select.value) {
                select.value = 'auto';
                apply('auto');
            }

            // Revealed only once the script is running, so a reader without
            // JavaScript is not shown a control that cannot do anything.
            picker.hidden = false;

            select.addEventListener('change', function () {
                apply(select.value);
            });
        })();
    </script>
</body>
</html>`))

// RenderPage produces the finished HTML.
func RenderPage(data PageData) (string, error) {
	var rendered strings.Builder
	if err := pageTemplate.Execute(&rendered, templateData{PageData: data, Upload: newUploadView(data), Themes: Themes}); err != nil {
		return "", fmt.Errorf("rendering page: %w", err)
	}
	return rendered.String(), nil
}

// WriteFavicon places the embedded icon next to the page.
//
// It is rewritten on every run rather than only when missing: that keeps a
// deploy of a new icon from needing any manual step on the volume.
func WriteFavicon(path string) error {
	if err := os.WriteFile(path, faviconICO, 0o644); err != nil {
		return fmt.Errorf("writing favicon to %s: %w", path, err)
	}
	return nil
}

// WritePage writes the rendered HTML to disk.
func WritePage(path, html string) error {
	if err := os.WriteFile(path, []byte(html), 0o644); err != nil {
		return fmt.Errorf("writing page to %s: %w", path, err)
	}
	return nil
}
