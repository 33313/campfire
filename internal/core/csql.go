package core

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
	_ "time/tzdata"

	"github.com/33313/campfire/internal/csql"
	"github.com/33313/campfire/internal/store"
)

type resolver struct {
	ctx      context.Context
	q        store.Q
	me       int64
	now      time.Time
	viewName string
}

func (r resolver) Me() int64      { return r.me }
func (r resolver) Now() time.Time { return r.now }

func (r resolver) StateExists(name string) bool {
	return r.viewName != "" || store.StateNameExists(r.ctx, r.q, name)
}

func (r resolver) Resolve(field, name string) (int64, error) {
	switch field {
	case "assignee", "reporter":
		u, err := store.UserByUsername(r.ctx, r.q, name)
		if err != nil {
			return 0, fmt.Errorf("no user is called %q", name)
		}
		return u.ID, nil
	case "label":
		l, err := store.LabelByName(r.ctx, r.q, name)
		if err != nil {
			return 0, fmt.Errorf("no label is called %q", name)
		}
		return l.ID, nil
	case "team":
		if t, err := store.TeamByCode(r.ctx, r.q, name); err == nil {
			return t.ID, nil
		}
		if t, err := store.TeamByName(r.ctx, r.q, name); err == nil {
			return t.ID, nil
		}
		return 0, fmt.Errorf("no team has the code or name %q", name)
	case "bucket":
		if _, _, ok := store.ParseIdentifier(name); ok {
			it, err := store.ItemByIdentifier(r.ctx, r.q, name)
			if err != nil {
				return 0, fmt.Errorf("no item is %s", name)
			}
			if it.Kind != store.KindBucket {
				return 0, fmt.Errorf("%s is a ticket, not a bucket", name)
			}
			return it.ID, nil
		}
		found, err := store.BucketsTitled(r.ctx, r.q, name)
		if err != nil {
			return 0, err
		}
		switch len(found) {
		case 0:
			return 0, fmt.Errorf("no bucket is called %q", name)
		case 1:
			return found[0].ID, nil
		}
		identifiers := make([]string, len(found))
		for i, bucket := range found {
			identifiers[i] = bucket.Identifier
		}
		return 0, fmt.Errorf("%d buckets are called %q (%s); use the identifier",
			len(found), name, strings.Join(identifiers, ", "))
	}
	return 0, fmt.Errorf("%s doesn't take names", field)
}

func zone(tz string) (*time.Location, error) {
	if tz == "" {
		return time.UTC, nil
	}
	loc, err := time.LoadLocation(tz)
	if err != nil {
		return nil, invalidField("tz", "%q is not a time zone; use a name such as Europe/Warsaw", tz)
	}
	return loc, nil
}

func (s *Service) queryResolver(ctx context.Context, a Actor, loc *time.Location) resolver {
	return resolver{ctx: ctx, q: s.DB.R, me: a.UserID, now: time.UnixMicro(s.Clock()).In(loc)}
}

func (r resolver) parse(query string) (csql.Node, error) {
	n, err := csql.Parse(query)
	if err == nil && n != nil {
		err = csql.Resolve(n, r)
	}
	if e, ok := errors.AsType[*csql.Error](err); ok {
		if r.viewName != "" {
			return nil, invalidField("viewIds", "the saved view %q can't be applied: %s", r.viewName, e.Msg)
		}
		return nil, &Error{Code: CodeInvalid, Field: "query", Message: e.Msg, Span: []int{e.Pos, e.End}}
	}
	return n, err
}

const maxCombined = 5 * csql.MaxConditions

func (s *Service) storeFilter(ctx context.Context, a Actor, f Filter) (store.ItemFilter, error) {
	sf := store.ItemFilter{NoDescriptions: f.NoDescriptions}
	loc, err := zone(f.TZ)
	if err != nil {
		return sf, err
	}
	r := s.queryResolver(ctx, a, loc)
	n, err := r.parse(f.Query)
	if err != nil {
		return sf, err
	}
	var all []csql.Node
	if n != nil {
		all = append(all, n)
	}
	conditions := csql.Conditions(n)
	for _, id := range f.ViewIDs {
		name, query, err := store.SavedViewQuery(ctx, s.DB.R, id)
		if err != nil {
			return sf, mapErr(err)
		}
		r.viewName = name
		vn, err := r.parse(query)
		if err != nil {
			return sf, err
		}
		if vn == nil {
			continue
		}
		conditions += csql.Conditions(vn)
		if conditions > maxCombined {
			return sf, invalidField("viewIds", "the filter and its saved views have more than %d conditions together; use fewer views", maxCombined)
		}
		all = append(all, vn)
	}
	if len(all) > 0 {
		sf.Where, sf.WhereArgs = csql.Compile(csql.And{Of: all})
	}
	if f.HideDoneBuckets {
		sf.BucketsDoneSince = r.now.UnixMicro() - DoneFor
	}
	return sf, nil
}

func humanize(v *store.SavedView) {
	names := map[csql.Ref]string{}
	for _, r := range v.Refs {
		if r.Name == "" {
			v.Missing = append(v.Missing, fmt.Sprintf("deleted %s #%d", r.Field, r.ID))
			continue
		}
		names[csql.Ref{Field: r.Field, ID: r.ID}] = r.Name
	}
	n, err := csql.Parse(v.Query)
	if err != nil {
		return
	}
	v.Query = csql.Format(n, func(field string, id int64) (string, bool) {
		s, ok := names[csql.Ref{Field: field, ID: id}]
		return s, ok
	})
}
