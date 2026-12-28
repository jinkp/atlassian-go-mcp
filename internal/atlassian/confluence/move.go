package confluence

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
)

// MoveRequest moves a page: append puts it under the target, and before and after
// next to it. LosePlace accepts to move a page that has no parent, which cannot be
// put back. WiderAccess accepts that more people may see or edit it in the new place,
// because of the pages above it.
type MoveRequest struct {
	PageID      string `json:"page_id"`
	TargetID    string `json:"target_id"`
	Position    string `json:"position"`
	LosePlace   bool   `json:"-"`
	WiderAccess bool   `json:"-"`
}

// PagePlace is where a page is.
type PagePlace struct {
	SpaceID    string `json:"space_id"`
	ParentID   string `json:"parent_id,omitempty"`
	ParentType string `json:"parent_type,omitempty"`
}

// MoveResult is a page that was moved, where it was, and the move that puts it
// back. SameOrder is false when that one leaves it last among its siblings.
type MoveResult struct {
	Title string `json:"title"`
	MoveRequest
	Before  PagePlace `json:"before"`
	PutBack *PutBack  `json:"put_back,omitempty"`
	// PutBackNote: going back needs WiderAccess, which the user decides
	PutBackNote string `json:"put_back_note,omitempty"`
}

// PutBack is the move that puts a page back.
type PutBack struct {
	MoveRequest
	SameOrder bool `json:"same_order"`
}

type placedPage struct {
	Title      string `json:"title"`
	SpaceID    string `json:"spaceId"`
	ParentID   string `json:"parentId"`
	ParentType string `json:"parentType"`
}

func (s *ConfluenceService) getPlace(ctx context.Context, id string) (*placedPage, error) {
	var p placedPage
	return &p, s.call(ctx, http.MethodGet, apiV2+"/pages/"+id, nil, &p)
}

// MovePage moves a page, with the ones below it.
func (s *ConfluenceService) MovePage(ctx context.Context, r MoveRequest) (*MoveResult, error) {
	if err := errors.Join(checkID("page_id", r.PageID), checkID("target_id", r.TargetID)); err != nil {
		return nil, err
	}
	switch {
	case r.Position != "append" && r.Position != "before" && r.Position != "after":
		return nil, errors.New("confluence: position must be append, before or after")
	case r.PageID == r.TargetID:
		return nil, errors.New("confluence: a page cannot be moved to itself")
	}
	page, err := s.getPlace(ctx, r.PageID)
	if err != nil {
		return nil, err
	}
	if r.Position != "append" {
		target, err := s.getPlace(ctx, r.TargetID)
		if err != nil {
			return nil, fmt.Errorf("the target %s: %w", r.TargetID, err)
		}
		if target.ParentID == "" {
			// documented: such a page does not show up in the tree of the space
			return nil, fmt.Errorf("confluence: page %s has no parent, and next to it the page would be at the top level of the space, where it is hard to find: use append", r.TargetID)
		}
	}
	now, then, placesErr := s.placesOf(ctx, r.PageID, r.TargetID, r.Position == "append")
	if !r.WiderAccess {
		if placesErr == nil {
			err = s.sameAccess(ctx, now, then)
		} else {
			err = placesErr
		}
		if err != nil {
			return nil, advise(err, "move")
		}
	}
	out := &MoveResult{Title: page.Title, MoveRequest: r, Before: PagePlace{page.SpaceID, page.ParentID, page.ParentType}}
	was := fmt.Sprintf("in the space %s, without a parent", page.SpaceID)
	if page.ParentID != "" {
		was = fmt.Sprintf("in the space %s, under %s", page.SpaceID, page.ParentID)
		if out.PutBack, err = s.putBack(ctx, r.PageID, page); err != nil {
			return nil, fmt.Errorf("the place where the page is could not be read, and it was not moved: %w", err)
		}
		if placesErr == nil {
			out.PutBackNote = s.putBackNote(ctx, now, then)
		} else {
			out.PutBackNote = "It is not known whether going back needs wider_access: " + placesErr.Error()
		}
	} else if !r.LosePlace {
		return nil, fmt.Errorf("confluence: page %s has no parent, so it could not be put back later. To move it anyway, use lose_place", r.PageID)
	}
	err = s.call(ctx, http.MethodPut, apiV1+"/content/"+r.PageID+"/move/"+r.Position+"/"+r.TargetID, nil, nil)
	if mayBeDone(err) {
		back := ""
		if b, jsonErr := json.Marshal(out.PutBack); out.PutBack != nil && jsonErr == nil {
			back = fmt.Sprintf(`. If it was moved, this puts it back: "put_back":%s`, b)
			if out.PutBackNote != "" {
				back += ". " + out.PutBackNote
			}
		}
		return nil, fmt.Errorf("%w. It is not known whether the page was moved: look at it before you try again. It was %s%s", err, was, back)
	}
	if err != nil {
		return nil, err
	}
	return out, nil
}

// maxChildPages is a guard against a list that never ends.
const maxChildPages = 20

// putBack is the move that puts a page where it is now: next to a sibling, to keep
// the order, or under its parent.
func (s *ConfluenceService) putBack(ctx context.Context, id string, page *placedPage) (*PutBack, error) {
	type child struct {
		ID       string `json:"id"`
		Type     string `json:"type"`
		Position *int64 `json:"childPosition"`
	}
	under := &PutBack{MoveRequest: MoveRequest{PageID: id, TargetID: page.ParentID, Position: "append"}}
	if page.ParentType != "page" && page.ParentType != "folder" {
		return under, nil
	}
	if err := checkID("the parent", page.ParentID); err != nil {
		return nil, err
	}
	var children []child
	cursor := ""
	for n := 0; ; n++ {
		if n == maxChildPages {
			return under, nil
		}
		var list struct {
			Results []child   `json:"results"`
			Links   confLinks `json:"_links"`
		}
		if err := s.call(ctx, http.MethodGet, apiV2+"/"+page.ParentType+"s/"+page.ParentID+"/direct-children?"+pageOf(250, 250, cursor).Encode(), nil, &list); err != nil {
			return nil, err
		}
		children = append(children, list.Results...)
		if cursor = extractCursor(list.Links.Next); cursor == "" {
			break
		}
	}
	if len(children) == 1 && children[0].ID == id {
		under.SameOrder = true
		return under, nil
	}
	if slices.ContainsFunc(children, func(c child) bool { return c.Position == nil }) {
		return under, nil // the order is not known
	}
	slices.SortStableFunc(children, func(a, b child) int { return cmp.Compare(*a.Position, *b.Position) })
	i := slices.IndexFunc(children, func(c child) bool { return c.ID == id })
	switch {
	case i < 0:
		return under, nil
	case i > 0 && children[i-1].Type == "page":
		return &PutBack{MoveRequest{PageID: id, TargetID: children[i-1].ID, Position: "after"}, true}, nil
	case i+1 < len(children) && children[i+1].Type == "page":
		return &PutBack{MoveRequest{PageID: id, TargetID: children[i+1].ID, Position: "before"}, true}, nil
	}
	under.SameOrder = i == len(children)-1
	return under, nil
}

// CopiedPage is the new page of a copy.
type CopiedPage struct {
	PageID     string `json:"page_id"`
	Title      string `json:"title"`
	SpaceKey   string `json:"space_key,omitempty"`
	ParentID   string `json:"parent_id"`
	CopiedFrom string `json:"copied_from"`
}

// CopyPage copies one page under another one, with its attachments, labels,
// properties, content of apps and restrictions, and without the pages below it. If
// more people could see or edit the copy, because of the pages above the original, it
// is refused unless widerAccess.
func (s *ConfluenceService) CopyPage(ctx context.Context, pageID, parentID, title string, widerAccess bool) (*CopiedPage, error) {
	if err := errors.Join(checkID("page_id", pageID), checkID("parent_id", parentID)); err != nil {
		return nil, err
	}
	if title == "" {
		return nil, errors.New("confluence: title is required: a space cannot have two pages with the same one")
	}
	if !widerAccess {
		now, then, err := s.placesOf(ctx, pageID, parentID, true)
		if err == nil {
			err = s.sameAccess(ctx, now, then)
		}
		if err != nil {
			return nil, advise(err, "copy")
		}
	}
	var made struct {
		ID    string `json:"id"`
		Title string `json:"title"`
		Space struct {
			Key string `json:"key"`
		} `json:"space"`
	}
	err := s.call(ctx, http.MethodPost, apiV1+"/content/"+pageID+"/copy", map[string]any{
		"copyAttachments": true, "copyLabels": true, "copyProperties": true, "copyCustomContents": true,
		"copyPermissions": true, // without them, a page that few people see would be open to more
		"pageTitle":       title,
		"destination":     map[string]any{"type": "parent_page", "value": parentID},
	}, &made)
	if mayBeDone(err) {
		return nil, fmt.Errorf("%w. It is not known whether the copy was made: look for %q under %s before you try again", err, title, parentID)
	}
	if err != nil {
		return nil, err
	}
	return &CopiedPage{made.ID, made.Title, made.Space.Key, parentID, pageID}, nil
}
