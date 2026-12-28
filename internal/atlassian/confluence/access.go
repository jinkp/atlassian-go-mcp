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

// getAncestors lists what is above something.
func (s *ConfluenceService) getAncestors(ctx context.Context, from ancestor) ([]ancestor, error) {
	const most = 250
	var all []ancestor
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

// accessError is why more people could see or edit a page in another place, or, when
// it is unknown, why it cannot be told.
type accessError struct {
	error
	unknown bool
}

func (e *accessError) Unwrap() error { return e.error }

// advise adds to err what to do: when it may be temporary, to try again, and not to
// accept what could be known then.
func advise(err error, verb string) error {
	var access *accessError
	if errors.As(err, &access) && access.unknown && temporary(err) {
		return fmt.Errorf("%w. It may be temporary: try again", err)
	}
	return fmt.Errorf("%w. To %s it anyway, use wider_access", err, verb)
}

// temporary says whether a reading that failed with err may work later.
func temporary(err error) bool {
	return !errors.Is(err, errNoState) && (errors.Is(err, ErrRateLimit) || mayBeDone(err))
}

var errNoState = errors.New("Confluence does not say it")

// placesOf returns what is above a page now, and what will be under target, or next
// to it when under is false.
func (s *ConfluenceService) placesOf(ctx context.Context, pageID, target string, under bool) (now, then []ancestor, err error) {
	now, err = s.getAncestors(ctx, ancestor{pageID, "page"})
	if err != nil {
		return nil, nil, &accessError{fmt.Errorf("it is not known whether what is above page %s restricts it: %w", pageID, err), true}
	}
	// The parent of a page can be a folder and others, and its ID does not tell.
	var is ancestor
	for _, kind := range []string{"page", "folder", "whiteboard", "database", "embed"} {
		is = ancestor{target, kind}
		if then, err = s.getAncestors(ctx, is); !errors.Is(err, ErrNotFound) {
			break
		}
	}
	if err != nil {
		return nil, nil, &accessError{fmt.Errorf("it is not known what is above %s: %w", target, err), true}
	}
	if under {
		then = append(then, is)
	}
	return now, then, nil
}

// sameAccess returns an error if a page that goes from under now to under then could
// be seen or edited by more people: something of now has restrictions and is not in
// then, or it cannot be known.
func (s *ConfluenceService) sameAccess(ctx context.Context, now, then []ancestor) error {
	for _, a := range now {
		if slices.ContainsFunc(then, func(b ancestor) bool { return b.ID == a.ID }) {
			continue // it is above both
		}
		var is struct {
			State string `json:"state"`
		}
		err := errNoState
		if a.Type != "embed" { // the API has no address for its state
			err = s.call(ctx, http.MethodGet, a.path()+"/restriction-state", nil, &is)
		}
		if err != nil {
			return &accessError{fmt.Errorf("it is not known whether the %s %s, which is above the page, restricts it: %w", a.Type, a.ID, err), true}
		}
		switch is.State {
		case "OPEN":
		case "VIEW_RESTRICTED":
			return &accessError{fmt.Errorf("the %s %s, which is above the page, restricts who can see it, and out of it the page could be seen by more people", a.Type, a.ID), false}
		case "EDIT_RESTRICTED":
			return &accessError{fmt.Errorf("the %s %s, which is above the page, restricts who can edit it, and out of it the page could be edited by more people", a.Type, a.ID), false}
		default:
			return &accessError{fmt.Errorf("it is not known whether the %s %s, which is above the page, restricts it: its state is %q: %w", a.Type, a.ID, is.State, errNoState), true}
		}
	}
	return nil
}

// putBackNote says when the move that puts a page back needs wider_access: its new
// place, then, is restricted, and the old one, now, is not.
func (s *ConfluenceService) putBackNote(ctx context.Context, now, then []ancestor) string {
	err := s.sameAccess(ctx, then, now)
	var access *accessError
	switch {
	case err == nil:
		return ""
	case errors.As(err, &access) && access.unknown:
		return "It is not known whether going back needs wider_access: " + err.Error()
	}
	return "Going back needs wider_access, if the user accepts it: once it is moved, " + err.Error()
}
