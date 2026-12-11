package api

import (
	"io"
	"net/http"
	"time"

	"github.com/33313/campfire/internal/core"
	"github.com/33313/campfire/internal/store"
	"github.com/33313/campfire/internal/updates"
)

// Every route here corresponds to exactly one operation in api/openapi.yaml.
// The MCP tool list is derived from the same correspondence over the exposed
// subset (SPEC.md §14.1, §14.3).
func (s *Server) routes() {
	// Instance and authentication.
	s.handle("GET /api/instance", s.getInstance)
	s.handle("POST /api/instance/bootstrap", s.bootstrap)
	s.handle("GET /api/instance/updates", s.getUpdates)
	s.handle("POST /api/instance/updates", s.installUpdate)
	s.handle("PUT /api/instance/updates", s.setUpdates)
	s.handle("GET /api/themes", s.getThemes)
	s.handle("PUT /api/themes/{scope}", s.setThemes)
	s.handle("PUT /api/instance/appearance", s.setAppearance)
	s.handle("GET /api/instance/icon", s.getTabIcon)
	s.handle("PUT /api/instance/icon", s.setTabIcon)
	s.handle("DELETE /api/instance/icon", s.removeTabIcon)
	s.handle("GET /api/instance/data", s.getData)
	s.handle("POST /api/instance/data", s.moveData)
	s.handle("POST /api/icon-sets", s.createIconSet)
	s.handle("PATCH /api/icon-sets/{id}", s.updateIconSet)
	s.handle("DELETE /api/icon-sets/{id}", s.deleteIconSet)
	s.handle("POST /api/auth/signin", s.signIn)
	s.handle("POST /api/auth/signout", s.signOut)
	s.handle("GET /api/auth/session", s.session)
	s.handle("POST /api/auth/redeem", s.redeem)
	s.handle("POST /api/auth/password", s.changePassword)
	s.handle("POST /api/auth/totp/setup", s.setupTOTP)
	s.handle("POST /api/auth/totp/enable", s.enableTOTP)
	s.handle("POST /api/auth/totp/disable", s.disableTOTP)

	// Users and credentials.
	s.handle("GET /api/users", s.listUsers)
	s.handle("GET /api/users/{username}/profile", s.profile)
	s.handle("POST /api/users", s.createUser)
	s.handle("PATCH /api/users/{id}", s.updateUser)
	s.handle("POST /api/users/{id}/reset", s.createReset)
	s.handle("PATCH /api/profile", s.updateProfile)
	s.handle("POST /api/invitations", s.createInvitation)
	s.handle("GET /api/agent-tokens", s.listAgentTokens)
	s.handle("POST /api/agent-tokens", s.issueAgentToken)
	s.handle("DELETE /api/agent-tokens/{id}", s.revokeAgentToken)

	// Teams, membership and work states.
	s.handle("GET /api/teams", s.listTeams)
	s.handle("POST /api/teams", s.createTeam)
	s.handle("GET /api/teams/{id}", s.getTeam)
	s.handle("PATCH /api/teams/{id}", s.updateTeam)
	s.handle("POST /api/teams/{id}/archive", s.archiveTeam)
	s.handle("GET /api/teams/{id}/members", s.listMembers)
	s.handle("PUT /api/teams/{id}/members/{userId}", s.setMember)
	s.handle("DELETE /api/teams/{id}/members/{userId}", s.removeMember)
	s.handle("GET /api/teams/{id}/states", s.listStates)
	s.handle("POST /api/teams/{id}/states", s.createState)
	s.handle("PATCH /api/states/{id}", s.updateState)
	s.handle("DELETE /api/states/{id}", s.deleteState)

	// Views over items.
	s.handle("GET /api/teams/{id}/board", s.board)
	s.handle("GET /api/teams/{id}/backlog", s.backlog)
	s.handle("GET /api/teams/{id}/views", s.listViews)
	s.handle("POST /api/views", s.createView)
	s.handle("PATCH /api/views/{id}", s.updateView)
	s.handle("DELETE /api/views/{id}", s.deleteView)
	s.handle("GET /api/buckets", s.bucketIndex)

	// Items.
	s.handle("GET /api/items", s.listItems)
	s.handle("GET /api/items/suggestions", s.suggestItems)
	s.handle("POST /api/items", s.createItem)
	s.handle("POST /api/items/bulk", s.bulkEdit)
	s.handle("GET /api/items/{id}", s.getItem)
	s.handle("PATCH /api/items/{id}", s.updateItem)
	s.handle("DELETE /api/items/{id}", s.deleteItem)
	s.handle("GET /api/items/{id}/impact", s.itemImpact)
	s.handle("POST /api/items/{id}/move", s.moveItem)
	s.handle("POST /api/items/{id}/rank", s.rankItem)
	s.handle("POST /api/items/{id}/clone", s.cloneItem)
	s.handle("POST /api/items/{id}/split", s.splitItem)
	s.handle("POST /api/items/{id}/reassign", s.reassignBucket)
	s.handle("GET /api/items/{id}/contents", s.bucketContents)
	s.handle("POST /api/items/{id}/labels", s.addLabel)
	s.handle("DELETE /api/items/{id}/labels/{name}", s.removeLabel)
	s.handle("POST /api/items/{id}/relations", s.addRelation)
	s.handle("POST /api/items/{id}/pull-requests", s.addManualPull)
	s.handle("DELETE /api/items/{id}/pull-requests/{pullId}", s.removeManualPull)
	s.handle("DELETE /api/relations/{id}", s.removeRelation)
	s.handle("GET /api/items/{id}/comments", s.listComments)
	s.handle("POST /api/items/{id}/comments", s.addComment)
	s.handle("PATCH /api/comments/{id}", s.updateComment)
	s.handle("DELETE /api/comments/{id}", s.deleteComment)
	s.handle("POST /api/images", s.uploadImage)
	s.handle("GET /api/images/{id}", s.getImage)
	s.handle("GET /api/lookup/{identifier}", s.lookup)
	s.handle("GET /api/labels", s.listLabels)

	// Snapshots.
	s.handle("GET /api/snapshots", s.listSnapshots)
	s.handle("POST /api/snapshots", s.createSnapshot)
	s.handle("DELETE /api/snapshots/{name}", s.deleteSnapshot)
	s.handle("POST /api/restore", s.restoreSnapshot)

	// Forges (DEV-114).
	s.handle("GET /api/forges", s.listForges)
	s.handle("POST /api/forges", s.addForge)
	s.handle("PATCH /api/forges/{id}", s.setForgeToken)
	s.handle("DELETE /api/forges/{id}", s.deleteForge)
	s.handle("POST /api/forges/{id}/secret", s.rotateForgeSecret)
	s.handle("POST /api/forges/{id}/sync", s.syncForge)
	s.handle("POST /api/forges/{id}/webhook", s.forgeWebhook)

	// The audit log, and the stream that resumes from it.
	s.handle("GET /api/log", s.log)
	// Live updates are not described by the OpenAPI document, which does not
	// usefully describe a long-lived stream. Their contract is SPEC.md §12.
	s.mux.HandleFunc("GET /api/stream", s.streamHandler)
}

// Instance and authentication.

func (s *Server) getInstance(w http.ResponseWriter, r *http.Request, a core.Actor) (any, error) {
	needs, err := s.svc.NeedsBootstrap(r.Context())
	if err != nil {
		return nil, err
	}
	ap, err := s.svc.Appearance(r.Context())
	if err != nil {
		return nil, err
	}
	sets, err := s.svc.IconSets(r.Context())
	if err != nil {
		return nil, err
	}
	theme, err := s.svc.InstanceTheme(r.Context())
	if err != nil {
		return nil, err
	}
	return map[string]any{
		"needsBootstrap": needs,
		"bucketIcons":    store.BucketIcons,
		"bucketColors":   store.BucketColours,
		"appearance":     ap,
		"iconSets":       sets,
		"hiddenTabGrace": s.HiddenTabGrace.Milliseconds(),
		"imageMaxSize":   s.MaxImage,
		"theme":          theme,
	}, nil
}

func (s *Server) getThemes(w http.ResponseWriter, r *http.Request, a core.Actor) (any, error) {
	return s.svc.Themes(r.Context(), a)
}

func (s *Server) setThemes(w http.ResponseWriter, r *http.Request, a core.Actor) (any, error) {
	var in store.ThemeSettings
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	return nil, s.svc.SetThemeSettings(r.Context(), a, r.PathValue("scope"), in)
}

// setAppearance hides icon groups and colours from pickers and picks the
// colour mode (DEV-79).
func (s *Server) setAppearance(w http.ResponseWriter, r *http.Request, a core.Actor) (any, error) {
	var in core.AppearancePatch
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	return s.svc.SetAppearance(r.Context(), a, in)
}

// The browser tab's icon (DEV-178). The body of an upload is the icon itself,
// as with a picture.

func (s *Server) getTabIcon(w http.ResponseWriter, r *http.Request, a core.Actor) (any, error) {
	img, err := s.svc.TabIcon(r.Context())
	if err != nil {
		return nil, err
	}
	return file{img.ContentType, img.Data}, nil
}

func (s *Server) setTabIcon(w http.ResponseWriter, r *http.Request, a core.Actor) (any, error) {
	data, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	if err != nil {
		return nil, &core.Error{Code: core.CodeInvalid, Message: "the upload was incomplete; try again"}
	}
	return s.svc.SetTabIcon(r.Context(), a, data)
}

func (s *Server) removeTabIcon(w http.ResponseWriter, r *http.Request, a core.Actor) (any, error) {
	return s.svc.RemoveTabIcon(r.Context(), a)
}

// An instance's own bucket icons (DEV-79).

func (s *Server) createIconSet(w http.ResponseWriter, r *http.Request, a core.Actor) (any, error) {
	var in core.NewIconSet
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	return s.svc.CreateIconSet(r.Context(), a, in)
}

func (s *Server) updateIconSet(w http.ResponseWriter, r *http.Request, a core.Actor) (any, error) {
	id, err := pathID(r, "id")
	if err != nil {
		return nil, err
	}
	var in struct{ Hidden bool }
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	return nil, s.svc.SetIconSetHidden(r.Context(), a, id, in.Hidden)
}

func (s *Server) deleteIconSet(w http.ResponseWriter, r *http.Request, a core.Actor) (any, error) {
	id, err := pathID(r, "id")
	if err != nil {
		return nil, err
	}
	return nil, s.svc.DeleteIconSet(r.Context(), a, id)
}

// getUpdates says which version this is and whether a newer release exists.
func (s *Server) getUpdates(w http.ResponseWriter, r *http.Request, a core.Actor) (any, error) {
	if err := core.RequireInstanceAdmin(a); err != nil {
		return nil, err
	}
	if s.Updates == nil {
		return updates.Status{}, nil
	}
	automatic, err := s.svc.AutomaticUpdates(r.Context())
	if err != nil {
		return nil, err
	}
	return struct {
		updates.Status
		Automatic   bool   `json:"automatic"`
		Unavailable string `json:"unavailable,omitempty"`
	}{s.Updates.Status(), automatic && s.InstallUpdate != nil, s.UpdateUnavailable}, nil
}

// setUpdates turns automatic updates on or off (DEV-172). On needs the check
// running and a binary this instance can replace.
func (s *Server) setUpdates(w http.ResponseWriter, r *http.Request, a core.Actor) (any, error) {
	if err := core.RequireInstanceAdmin(a); err != nil {
		return nil, err
	}
	var in struct {
		Automatic bool `json:"automatic"`
	}
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	if in.Automatic && s.InstallUpdate == nil {
		return nil, &core.Error{Code: core.CodeInvalid, Message: "this instance cannot install updates", Field: "automatic"}
	}
	if in.Automatic && (s.Updates == nil || !s.Updates.Status().Check) {
		return nil, &core.Error{Code: core.CodeInvalid, Message: "the update check is off", Field: "automatic"}
	}
	if err := s.svc.SetAutomaticUpdates(r.Context(), a, in.Automatic); err != nil {
		return nil, err
	}
	return s.getUpdates(w, r, a)
}

func (s *Server) installUpdate(w http.ResponseWriter, r *http.Request, a core.Actor) (any, error) {
	if err := core.RequireInstanceAdmin(a); err != nil {
		return nil, err
	}
	if s.InstallUpdate == nil {
		return nil, &core.Error{Code: core.CodeInvalid, Message: "this instance cannot install updates"}
	}
	if err := s.InstallUpdate(r.Context()); err != nil {
		return nil, &core.Error{Code: core.CodeInvalid, Message: err.Error()}
	}
	return nil, nil
}

func (s *Server) bootstrap(w http.ResponseWriter, r *http.Request, a core.Actor) (any, error) {
	var in struct{ Username, Password string }
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	return s.svc.Bootstrap(r.Context(), in.Username, in.Password)
}

func (s *Server) signIn(w http.ResponseWriter, r *http.Request, a core.Actor) (any, error) {
	var in struct{ Username, Password, Code string }
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	res, err := s.svc.SignIn(r.Context(), in.Username, in.Password, in.Code)
	if err != nil {
		return nil, err
	}
	if res.Token != "" {
		s.setSession(w, r, res.Token)
		// The token travels in the cookie only; echoing it into the body would
		// put a credential somewhere a script can read it.
		res.Token = ""
	}
	return res, nil
}

func (s *Server) setSession(w http.ResponseWriter, r *http.Request, token string) {
	http.SetCookie(w, &http.Cookie{
		Name: sessionCookie, Value: token, Path: "/",
		HttpOnly: true, Secure: secure(r), SameSite: http.SameSiteLaxMode,
		Expires: time.Now().Add(30 * 24 * time.Hour),
	})
}

func (s *Server) signOut(w http.ResponseWriter, r *http.Request, a core.Actor) (any, error) {
	if err := s.svc.SignOut(r.Context(), a); err != nil {
		return nil, err
	}
	http.SetCookie(w, &http.Cookie{Name: sessionCookie, Value: "", Path: "/",
		HttpOnly: true, Secure: secure(r), SameSite: http.SameSiteLaxMode, MaxAge: -1})
	return nil, nil
}

func (s *Server) session(w http.ResponseWriter, r *http.Request, a core.Actor) (any, error) {
	if a.UserID == 0 {
		return nil, &core.Error{Code: core.CodeUnauthenticated, Message: "sign in first"}
	}
	teams, err := s.svc.MyTeams(r.Context(), a)
	if err != nil {
		return nil, err
	}
	return map[string]any{
		"user":  map[string]any{"id": a.UserID, "username": a.Username, "isAdmin": a.IsAdmin},
		"teams": teams,
	}, nil
}

func (s *Server) redeem(w http.ResponseWriter, r *http.Request, a core.Actor) (any, error) {
	var in struct{ Token, Username, Password string }
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	return s.svc.RedeemInvitation(r.Context(), in.Token, in.Username, in.Password)
}

func (s *Server) changePassword(w http.ResponseWriter, r *http.Request, a core.Actor) (any, error) {
	var in struct{ Current, Next string }
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	if err := s.svc.ChangePassword(r.Context(), a, in.Current, in.Next); err != nil {
		return nil, err
	}
	return nil, nil
}

func (s *Server) setupTOTP(w http.ResponseWriter, r *http.Request, a core.Actor) (any, error) {
	secret, uri, err := s.svc.SetupTOTP(r.Context(), a)
	if err != nil {
		return nil, err
	}
	return map[string]string{"secret": secret, "uri": uri}, nil
}

func (s *Server) enableTOTP(w http.ResponseWriter, r *http.Request, a core.Actor) (any, error) {
	var in struct{ Secret, Code string }
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	return nil, s.svc.EnableTOTP(r.Context(), a, in.Secret, in.Code)
}

func (s *Server) disableTOTP(w http.ResponseWriter, r *http.Request, a core.Actor) (any, error) {
	var in struct{ Password string }
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	return nil, s.svc.DisableTOTP(r.Context(), a, in.Password)
}

// Users and credentials.

func (s *Server) listUsers(w http.ResponseWriter, r *http.Request, a core.Actor) (any, error) {
	return s.svc.ListUsers(r.Context(), a, queryInt(r, "after"), int(queryInt(r, "limit")))
}

func (s *Server) createUser(w http.ResponseWriter, r *http.Request, a core.Actor) (any, error) {
	var in struct {
		Username, Password, Email string
		IsAdmin                   bool
	}
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	return s.svc.CreateUser(r.Context(), a, in.Username, in.Password, in.Email, in.IsAdmin)
}

func (s *Server) updateUser(w http.ResponseWriter, r *http.Request, a core.Actor) (any, error) {
	id, err := pathID(r, "id")
	if err != nil {
		return nil, err
	}
	var in struct{ IsAdmin bool }
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	return nil, s.svc.SetUserAdmin(r.Context(), a, id, in.IsAdmin)
}

func (s *Server) createReset(w http.ResponseWriter, r *http.Request, a core.Actor) (any, error) {
	id, err := pathID(r, "id")
	if err != nil {
		return nil, err
	}
	return s.svc.CreatePasswordReset(r.Context(), a, id)
}

func (s *Server) updateProfile(w http.ResponseWriter, r *http.Request, a core.Actor) (any, error) {
	var in struct{ Email, Avatar, Bio string }
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	return nil, s.svc.UpdateProfile(r.Context(), a, in.Email, in.Avatar, in.Bio)
}

// A user as everyone else sees them, addressed by the name in the URL rather
// than an id: the address a profile link carries is /users/marta.
func (s *Server) profile(w http.ResponseWriter, r *http.Request, a core.Actor) (any, error) {
	return s.svc.Profile(r.Context(), a, r.PathValue("username"))
}

func (s *Server) createInvitation(w http.ResponseWriter, r *http.Request, a core.Actor) (any, error) {
	return s.svc.CreateInvitation(r.Context(), a)
}

// listAgentTokens defaults to the caller's own tokens. An explicit userId of 0
// means every token in the instance, which only an instance administrator may
// ask for (SPEC.md §14.2).
func (s *Server) listAgentTokens(w http.ResponseWriter, r *http.Request, a core.Actor) (any, error) {
	userID := a.UserID
	if r.URL.Query().Has("userId") {
		userID = queryInt(r, "userId")
	}
	return s.svc.ListAgentTokens(r.Context(), a, userID)
}

func (s *Server) issueAgentToken(w http.ResponseWriter, r *http.Request, a core.Actor) (any, error) {
	var in struct{ Name string }
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	return s.svc.IssueAgentToken(r.Context(), a, in.Name)
}

func (s *Server) revokeAgentToken(w http.ResponseWriter, r *http.Request, a core.Actor) (any, error) {
	id, err := pathID(r, "id")
	if err != nil {
		return nil, err
	}
	return nil, s.svc.RevokeAgentToken(r.Context(), a, id)
}
