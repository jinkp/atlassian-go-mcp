package confluence

import (
	"context"
	"net/http"
	"regexp"
	"strconv"
	"strings"
)

// PageVersion is one version of a page.
type PageVersion struct {
	Number    int    `json:"number"`
	Title     string `json:"title,omitempty"` // only in a comparison
	Created   string `json:"created"`
	AuthorID  string `json:"author_id,omitempty"`
	Message   string `json:"message,omitempty"`
	MinorEdit bool   `json:"minor_edit,omitempty"`
}

// VersionList is a page of the versions of a page, the last one first.
type VersionList struct {
	Results    []PageVersion `json:"results"`
	NextCursor string        `json:"next_cursor,omitempty"`
}

// Comparison is what changed between two versions of a page: the lines that were
// removed start with "- ", the added ones with "+ ".
type Comparison struct {
	From      PageVersion `json:"from"`
	To        PageVersion `json:"to"`
	Changes   string      `json:"changes"`
	Truncated bool        `json:"truncated,omitempty"`
}

type versionJSON struct {
	Number    int    `json:"number"`
	CreatedAt string `json:"createdAt"`
	AuthorID  string `json:"authorId"`
	Message   string `json:"message"`
	MinorEdit bool   `json:"minorEdit"`
}

func (v versionJSON) toVersion(title string) PageVersion {
	return PageVersion{v.Number, title, v.CreatedAt, v.AuthorID, v.Message, v.MinorEdit}
}

// GetVersions lists the versions of a page.
func (s *ConfluenceService) GetVersions(ctx context.Context, pageID string, limit int, cursor string) (*VersionList, error) {
	if err := checkID("page_id", pageID); err != nil {
		return nil, err
	}
	q := pageOf(limit, 25, cursor)
	q.Set("sort", "-modified-date")
	var list struct {
		Results []versionJSON `json:"results"`
		Links   confLinks     `json:"_links"`
	}
	if err := s.call(ctx, http.MethodGet, apiV2+"/pages/"+pageID+"/versions?"+q.Encode(), nil, &list); err != nil {
		return nil, err
	}
	out := &VersionList{Results: make([]PageVersion, len(list.Results)), NextCursor: extractCursor(list.Links.Next)}
	for i, v := range list.Results {
		out.Results[i] = v.toVersion("")
	}
	return out, nil
}

// CompareVersions compares the text of two versions of a page, with its format.
// to is the current one when it is 0.
func (s *ConfluenceService) CompareVersions(ctx context.Context, pageID string, from, to int) (*Comparison, error) {
	if err := checkID("page_id", pageID); err != nil {
		return nil, err
	}
	read := func(version int) (PageVersion, []string, error) {
		path := apiV2 + "/pages/" + pageID + "?body-format=storage"
		if version > 0 {
			path += "&version=" + strconv.Itoa(version)
		}
		var page struct {
			Title   string      `json:"title"`
			Version versionJSON `json:"version"`
			Body    struct {
				Storage struct {
					Value string `json:"value"`
				} `json:"storage"`
			} `json:"body"`
		}
		err := s.call(ctx, http.MethodGet, path, nil, &page)
		return page.Version.toVersion(page.Title), storageLines(page.Body.Storage.Value), err
	}
	old, oldLines, err := read(from)
	if err != nil {
		return nil, err
	}
	now, nowLines, err := read(to)
	if err != nil {
		return nil, err
	}
	out := &Comparison{From: old, To: now, Changes: diffLines(oldLines, nowLines)}
	if len(out.Changes) > maxChanges {
		out.Changes = out.Changes[:strings.LastIndexByte(out.Changes[:maxChanges], '\n')+1]
		out.Truncated = true
	}
	return out, nil
}

// maxChanges is the most text of a comparison, in bytes.
const maxChanges = 50_000

// blockEnd is where a block of the storage format ends: Confluence keeps the whole
// page in one line.
var blockEnd = regexp.MustCompile(`</(?:p|h[1-6]|li|ul|ol|tr|table|tbody|colgroup|pre|blockquote|div|ac:[a-z-]+)>|<(?:br|hr)\s*/?>|<(?:ul|ol|table|tbody|tr)(?:\s[^>]*)?>`)

func storageLines(body string) []string {
	body = blockEnd.ReplaceAllString(body, "$0\n")
	return strings.FieldsFunc(body, func(r rune) bool { return r == '\n' || r == '\r' })
}

// maxCells is the most memory for the shortest list of changes. Beyond it, the part
// that is different is shown as removed and added again.
const maxCells = 4_000_000

// diffLines is the changes from a to b, with a line of context around them. A line
// "..." is what is equal and is not shown. It is empty when nothing changed.
func diffLines(a, b []string) string {
	start := 0
	for start < len(a) && start < len(b) && a[start] == b[start] {
		start++
	}
	end := 0
	for end < len(a)-start && end < len(b)-start && a[len(a)-1-end] == b[len(b)-1-end] {
		end++
	}
	midA, midB := a[start:len(a)-end], b[start:len(b)-end]

	type line struct {
		mark byte
		text string
	}
	lines := make([]line, 0, len(a)+len(midB))
	add := func(mark byte, texts ...string) {
		for _, text := range texts {
			lines = append(lines, line{mark, text})
		}
	}
	add(' ', a[:start]...)
	i, j := 0, 0
	if width := len(midB) + 1; (len(midA)+1)*width <= maxCells {
		// common[i*width+j] is how many lines midA[i:] and midB[j:] have in common
		common := make([]int32, (len(midA)+1)*width)
		for i := len(midA) - 1; i >= 0; i-- {
			for j := len(midB) - 1; j >= 0; j-- {
				if midA[i] == midB[j] {
					common[i*width+j] = common[(i+1)*width+j+1] + 1
				} else {
					common[i*width+j] = max(common[(i+1)*width+j], common[i*width+j+1])
				}
			}
		}
		for i < len(midA) && j < len(midB) {
			switch {
			case midA[i] == midB[j]:
				add(' ', midA[i])
				i, j = i+1, j+1
			case common[(i+1)*width+j] >= common[i*width+j+1]:
				add('-', midA[i])
				i++
			default:
				add('+', midB[j])
				j++
			}
		}
	}
	add('-', midA[i:]...)
	add('+', midB[j:]...)
	add(' ', a[len(a)-end:]...)

	var out strings.Builder
	last := -1 // the last line that was written
	for n, l := range lines {
		near := l.mark != ' ' || n > 0 && lines[n-1].mark != ' ' || n+1 < len(lines) && lines[n+1].mark != ' '
		if !near {
			continue
		}
		if out.Len() > 0 && last != n-1 {
			out.WriteString("...\n")
		}
		out.WriteByte(l.mark)
		out.WriteString(" " + l.text + "\n")
		last = n
	}
	return out.String()
}
