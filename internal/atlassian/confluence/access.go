package confluence

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
)

// ancestor is what is above a page: another page, a folder, a whiteboard...
type ancestor struct {
	ID   string `json:"id"`
	Type string `json:"type"`
}

func (a ancestor) path() string { return apiV2 + "/" + a.Type + "s/" + a.ID }

// getAncestors lists what is above a page.
func (s *ConfluenceService) getAncestors(ctx context.Context, id string) ([]ancestor, error) {
	const most = 250
	var all []ancestor
	from := ancestor{ID: id, Type: "page"}
	for range maxChildPages {
		var list struct {
			Results []ancestor `json:"results"`
		}
		if err := s.call(ctx, http.MethodGet, fmt.Sprintf("%s/ancestors?limit=%d", from.path(), most), nil, &list); err != nil {
			return nil, err
		}
		all = append(all, list.Results...)
		if len(list.Results) < most {
			return all, nil
		}
		from = list.Results[0] // documented: the others are above the highest one
	}
	return nil, errors.New("confluence: the page has too many levels above it")
}

// sameAccess returns an error if pageID, or its copy, could be seen or edited by more
// people under target, or next to it when under is false: something above pageID has
// restrictions and is not above the new place, or it cannot be known.
func (s *ConfluenceService) sameAccess(ctx context.Context, pageID, target string, under bool) error {
	above, err := s.getAncestors(ctx, pageID)
	if err != nil {
		return fmt.Errorf("it is not known whether what is above page %s restricts it: %w", pageID, err)
	}
	there, err := s.getAncestors(ctx, target)
	if err != nil {
		return fmt.Errorf("it is not known what is above page %s: %w", target, err)
	}
	for _, a := range above {
		if under && a.ID == target || slices.ContainsFunc(there, func(b ancestor) bool { return b.ID == a.ID }) {
			continue // it is above both
		}
		var is struct {
			State string `json:"state"`
		}
		err := errors.New("Confluence does not say it")
		if slices.Contains([]string{"page", "folder", "whiteboard", "database"}, a.Type) {
			err = s.call(ctx, http.MethodGet, a.path()+"/restriction-state", nil, &is)
		}
		if err != nil {
			return fmt.Errorf("it is not known whether the %s %s, which is above page %s, restricts it: %w", a.Type, a.ID, pageID, err)
		}
		switch is.State {
		case "OPEN":
		case "VIEW_RESTRICTED":
			return fmt.Errorf("confluence: the %s %s, which is above page %s, restricts who can see it, and in the new place it could be seen by more people", a.Type, a.ID, pageID)
		case "EDIT_RESTRICTED":
			return fmt.Errorf("confluence: the %s %s, which is above page %s, restricts who can edit it, and in the new place it could be edited by more people", a.Type, a.ID, pageID)
		default:
			return fmt.Errorf("confluence: it is not known whether the %s %s, which is above page %s, restricts it: its state is %q", a.Type, a.ID, pageID, is.State)
		}
	}
	return nil
}
