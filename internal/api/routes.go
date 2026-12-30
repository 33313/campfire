package api

import (
	"context"
	"io"
	"net/http"
	"time"

	"github.com/33313/campfire/internal/auth"
	"github.com/33313/campfire/internal/backup"
	"github.com/33313/campfire/internal/core"
	"github.com/33313/campfire/internal/store"
	"github.com/33313/campfire/internal/updates"
)

func (s *Server) routes() {
	s.handle("GET /api/instance", s.getInstance)
	s.handle("POST /api/instance/bootstrap", withBody(s.bootstrap))
	s.handle("GET /api/instance/status", s.getInstanceStatus)
	s.handle("GET /api/instance/updates", s.getUpdates)
	s.handle("POST /api/instance/updates", s.installUpdate)
	s.handle("PUT /api/instance/updates", s.setUpdates)
	s.handle("POST /api/instance/updates/check", s.checkUpdates)
	s.handle("GET /api/themes", s.getThemes)
	s.handle("PUT /api/themes/{scope}", withBody(s.setThemes))
	s.handle("PUT /api/instance/appearance", withBody(s.setAppearance))
	s.handle("GET /api/instance/icon", s.getTabIcon)
	s.handle("PUT /api/instance/icon", s.setTabIcon)
	s.handle("DELETE /api/instance/icon", s.removeTabIcon)
	s.handle("GET /api/instance/data", s.getData)
	s.handle("POST /api/instance/data", s.moveData)
	s.handle("POST /api/icon-sets", withBody(s.createIconSet))
	s.handle("PATCH /api/icon-sets/{id}", withIDBody(s.updateIconSet))
	s.handle("DELETE /api/icon-sets/{id}", withID(s.deleteIconSet))
	s.handle("POST /api/auth/signin", withBody(s.signIn))
	s.handle("POST /api/auth/signout", s.signOut)
	s.handle("GET /api/auth/session", s.session)
	s.handle("POST /api/auth/link", withBody(s.checkLink))
	s.handle("POST /api/auth/redeem", withBody(s.redeem))
	s.handle("POST /api/auth/password", withBody(s.changePassword))
	s.handle("POST /api/auth/totp/setup", s.setupTOTP)
	s.handle("POST /api/auth/totp/enable", withBody(s.enableTOTP))
	s.handle("POST /api/auth/totp/disable", withBody(s.disableTOTP))
	s.handle("GET /api/auth/totp/recovery-codes", s.countRecoveryCodes)
	s.handle("POST /api/auth/totp/recovery-codes", withBody(s.createRecoveryCodes))

	s.handle("GET /api/users", s.listUsers)
	s.handle("GET /api/users/{username}/profile", s.profile)
	s.handle("POST /api/users", withBody(s.createUser))
	s.handle("PATCH /api/users/{id}", withIDBody(s.updateUser))
	s.handle("POST /api/users/{id}/reset", withID(s.createReset))
	s.handle("DELETE /api/users/{id}/totp", withID(s.resetTOTP))
	s.handle("PATCH /api/profile", withBody(s.updateProfile))
	s.handle("POST /api/invitations", s.createInvitation)
	s.handle("GET /api/agent-tokens", s.listAgentTokens)
	s.handle("POST /api/agent-tokens", withBody(s.issueAgentToken))
	s.handle("DELETE /api/agent-tokens/{id}", withID(s.revokeAgentToken))

	s.handle("GET /api/teams", s.listTeams)
	s.handle("POST /api/teams", withBody(s.createTeam))
	s.handle("GET /api/teams/{id}", withID(s.getTeam))
	s.handle("PATCH /api/teams/{id}", withIDBody(s.updateTeam))
	s.handle("POST /api/teams/{id}/archive", withIDBody(s.archiveTeam))
	s.handle("GET /api/teams/{id}/members", withID(s.listMembers))
	s.handle("PUT /api/teams/{id}/members/{userId}", s.setMember)
	s.handle("DELETE /api/teams/{id}/members/{userId}", s.removeMember)
	s.handle("GET /api/teams/{id}/states", withID(s.listStates))
	s.handle("POST /api/teams/{id}/states", withIDBody(s.createState))
	s.handle("PATCH /api/states/{id}", withIDBody(s.updateState))
	s.handle("DELETE /api/states/{id}", withID(s.deleteState))

	s.handle("GET /api/teams/{id}/board", withID(s.board))
	s.handle("GET /api/teams/{id}/board/{stateId}", withID(s.boardColumn))
	s.handle("GET /api/teams/{id}/backlog", withID(s.backlog))
	s.handle("GET /api/teams/{id}/views", withID(s.listViews))
	s.handle("POST /api/views", withBody(s.createView))
	s.handle("PATCH /api/views/{id}", withIDBody(s.updateView))
	s.handle("DELETE /api/views/{id}", withID(s.deleteView))
	s.handle("GET /api/buckets", s.bucketIndex)
	s.handle("GET /api/buckets/states", s.bucketStates)

	s.handle("GET /api/items", s.listItems)
	s.handle("GET /api/items/suggestions", s.suggestItems)
	s.handle("POST /api/items", withBody(s.createItem))
	s.handle("POST /api/items/bulk", withBody(s.bulkEdit))
	s.handle("GET /api/items/{id}", withID(s.getItem))
	s.handle("PATCH /api/items/{id}", withIDBody(s.updateItem))
	s.handle("DELETE /api/items/{id}", withID(s.deleteItem))
	s.handle("GET /api/items/{id}/impact", withID(s.itemImpact))
	s.handle("POST /api/items/{id}/move", withIDBody(s.moveItem))
	s.handle("POST /api/items/{id}/rank", withIDBody(s.rankItem))
	s.handle("POST /api/items/{id}/clone", withID(s.cloneItem))
	s.handle("POST /api/items/{id}/split", withIDBody(s.splitItem))
	s.handle("POST /api/items/{id}/reassign", withIDBody(s.reassignBucket))
	s.handle("GET /api/items/{id}/contents", withID(s.bucketContents))
	s.handle("POST /api/items/{id}/labels", withIDBody(s.addLabel))
	s.handle("DELETE /api/items/{id}/labels/{name}", withID(s.removeLabel))
	s.handle("POST /api/items/{id}/relations", withIDBody(s.addRelation))
	s.handle("POST /api/items/{id}/pull-requests", withIDBody(s.addManualPull))
	s.handle("DELETE /api/items/{id}/pull-requests/{pullId}", withID(s.removeManualPull))
	s.handle("DELETE /api/relations/{id}", withID(s.removeRelation))
	s.handle("GET /api/items/{id}/comments", withID(s.listComments))
	s.handle("POST /api/items/{id}/comments", withIDBody(s.addComment))
	s.handle("GET /api/items/{id}/history", withID(s.itemHistory))
	s.handle("PATCH /api/comments/{id}", withIDBody(s.updateComment))
	s.handle("DELETE /api/comments/{id}", withID(s.deleteComment))
	s.handle("POST /api/images", s.uploadImage)
	s.handle("GET /api/images/{id}", withID(s.getImage))
	s.handle("GET /{identifier}/media/{filename}", s.getMedium)
	s.handle("GET /api/items/{id}/media", s.gallery)
	s.handle("GET /api/unassigned-media", s.gallery)
	s.handle("POST /api/items/{id}/media", withIDBody(s.reserveMedium))
	s.handle("PUT /api/uploads/{id}", withID(s.uploadMedium))
	s.handle("POST /api/media/delete", withBody(s.deleteMedia))
	s.handle("GET /api/upload-errors", s.listUploadErrors)
	s.handle("DELETE /api/upload-errors/{id}", s.dismissUploadError)
	s.handle("GET /api/lookup/{identifier}", s.lookup)
	s.handle("GET /api/labels", s.listLabels)

	s.handle("GET /api/snapshots", s.listSnapshots)
	s.handle("POST /api/snapshots", s.createSnapshot)
	s.handle("GET /api/snapshots/import", s.checkImport)
	s.handle("POST /api/snapshots/import", s.importSnapshot)
	s.handle("GET /api/snapshots/{name}/export", s.exportSnapshot)
	s.handle("DELETE /api/snapshots/{name}", s.deleteSnapshot)
	s.handle("POST /api/snapshots/{name}/restore", s.applySnapshot)
	s.handle("POST /api/restore", s.restoreSnapshot)

	s.handle("GET /api/forges", s.listForges)
	s.handle("POST /api/forges", withBody(s.addForge))
	s.handle("PATCH /api/forges/{id}", withIDBody(s.setForgeToken))
	s.handle("DELETE /api/forges/{id}", withID(s.deleteForge))
	s.handle("POST /api/forges/{id}/secret", withID(s.rotateForgeSecret))
	s.handle("POST /api/forges/{id}/sync", withID(s.syncForge))
	s.handle("POST /api/forges/{id}/webhook", withID(s.forgeWebhook))

	s.handle("GET /api/log", s.log)
	s.patterns = append(s.patterns, "GET /api/stream")
	s.mux.HandleFunc("GET /api/stream", s.streamHandler)
}

func (s *Server) getInstance(w http.ResponseWriter, r *http.Request, a core.Actor) (any, error) {
	if id := r.URL.Query().Get("restore"); id != "" {
		last := s.Snapshots.LastRestore
		return map[string]bool{"finished": id == last.ID, "success": id == last.ID && last.Success}, nil
	}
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
	return map[string]any{
		"needsBootstrap": needs,
		"bucketIcons":    store.BucketIcons,
		"bucketColors":   store.BucketColours,
		"appearance":     ap,
		"iconSets":       sets,
		"hiddenTabGrace": s.HiddenTabGrace.Milliseconds(),
		"imageMaxSize":   s.MaxImage,
		"videoMaxSize":   s.MaxVideo,
	}, nil
}

func (s *Server) PageColors(r *http.Request) map[string]string {
	a, err := s.svc.ResolveSession(r.Context(), cookie(r, sessionCookie))
	if err != nil {
		core.Report(r.Context(), "page theme", a, err)
	}
	colors, err := s.svc.PageColors(r.Context(), a)
	if err != nil {
		core.Report(r.Context(), "page theme", a, err)
	}
	return colors
}

func (s *Server) getThemes(w http.ResponseWriter, r *http.Request, a core.Actor) (any, error) {
	return s.svc.Themes(r.Context(), a)
}

func (s *Server) setThemes(w http.ResponseWriter, r *http.Request, a core.Actor, in store.ThemeSettings) (any, error) {
	return nil, s.svc.SetThemeSettings(r.Context(), a, r.PathValue("scope"), in)
}

func (s *Server) setAppearance(w http.ResponseWriter, r *http.Request, a core.Actor, in core.AppearancePatch) (any, error) {
	return s.svc.SetAppearance(r.Context(), a, in)
}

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

func (s *Server) createIconSet(w http.ResponseWriter, r *http.Request, a core.Actor, in core.NewIconSet) (any, error) {
	return s.svc.CreateIconSet(r.Context(), a, in)
}

func (s *Server) updateIconSet(w http.ResponseWriter, r *http.Request, a core.Actor, id int64, in struct{ Hidden bool }) (any, error) {
	return nil, s.svc.SetIconSetHidden(r.Context(), a, id, in.Hidden)
}

func (s *Server) deleteIconSet(w http.ResponseWriter, r *http.Request, a core.Actor, id int64) (any, error) {
	return nil, s.svc.DeleteIconSet(r.Context(), a, id)
}

func (s *Server) getInstanceStatus(w http.ResponseWriter, r *http.Request, a core.Actor) (any, error) {
	counts, err := s.svc.InstanceCounts(r.Context(), a)
	if err != nil {
		return nil, err
	}
	c := s.Snapshots.Snapshots
	out := struct {
		store.InstanceCounts
		SnapshotsEnabled bool       `json:"snapshotsEnabled"`
		SnapshotInterval string     `json:"snapshotInterval"`
		LastSnapshot     *time.Time `json:"lastSnapshot,omitempty"`
		Replica          bool       `json:"replica"`
	}{InstanceCounts: counts, SnapshotsEnabled: c.Enabled, SnapshotInterval: c.Interval, Replica: c.Replica != ""}
	snaps, err := backup.List(c.Dir)
	if err != nil {
		return nil, backupErr(err)
	}
	for _, snap := range snaps {
		if out.LastSnapshot == nil || snap.Taken.After(*out.LastSnapshot) {
			out.LastSnapshot = &snap.Taken
		}
	}
	return out, nil
}

type updateStatus struct {
	updates.Status
	Automatic   bool   `json:"automatic"`
	Unavailable string `json:"unavailable,omitempty"`
}

func (s *Server) getUpdates(w http.ResponseWriter, r *http.Request, a core.Actor) (any, error) {
	if err := core.RequireInstanceAdmin(a); err != nil {
		return nil, err
	}
	if s.Updates == nil {
		return updateStatus{}, nil
	}
	automatic, err := s.svc.AutomaticUpdates(r.Context())
	if err != nil {
		return nil, err
	}
	return updateStatus{s.Updates.Status(), automatic && s.InstallUpdate != nil, s.UpdateUnavailable}, nil
}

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

func (s *Server) checkUpdates(w http.ResponseWriter, r *http.Request, a core.Actor) (any, error) {
	if err := core.RequireInstanceAdmin(a); err != nil {
		return nil, err
	}
	if s.Updates != nil {
		s.Updates.Check(context.WithoutCancel(r.Context()))
		s.Announce("updates")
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
	if err := s.InstallUpdate(r.Context(), a); err != nil {
		return nil, &core.Error{Code: core.CodeInvalid, Message: err.Error()}
	}
	return nil, nil
}

func (s *Server) bootstrap(w http.ResponseWriter, r *http.Request, a core.Actor, in struct{ Username, Password string }) (any, error) {
	return s.svc.Bootstrap(r.Context(), in.Username, in.Password)
}

func (s *Server) signIn(w http.ResponseWriter, r *http.Request, a core.Actor, in struct{ Username, Password, Code string }) (any, error) {
	res, err := s.svc.SignIn(withBrowser(r), in.Username, in.Password, in.Code)
	if err != nil {
		return nil, err
	}
	setSession(w, r, res.Token)
	return res, nil
}

func setSession(w http.ResponseWriter, r *http.Request, token string) {
	if token == "" {
		return
	}
	http.SetCookie(w, &http.Cookie{
		Name: sessionCookie, Value: token, Path: "/",
		HttpOnly: true, Secure: secure(r), SameSite: http.SameSiteLaxMode,
		Expires: time.Now().Add(30 * 24 * time.Hour),
	})
}

func withBrowser(r *http.Request) context.Context {
	return auth.WithBrowser(r.Context(), cookie(r, browserCookie))
}

func (s *Server) rememberBrowser(w http.ResponseWriter, r *http.Request, a core.Actor) error {
	mark, err := s.svc.BrowserMark(withBrowser(r), a)
	if err != nil {
		return err
	}
	http.SetCookie(w, &http.Cookie{
		Name: browserCookie, Value: mark, Path: "/api/auth",
		HttpOnly: true, Secure: secure(r), SameSite: http.SameSiteLaxMode,
		Expires: time.Now().Add(365 * 24 * time.Hour),
	})
	return nil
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
	if err := s.rememberBrowser(w, r, a); err != nil {
		return nil, err
	}
	return map[string]any{
		"user":  map[string]any{"id": a.UserID, "username": a.Username, "isAdmin": a.IsAdmin},
		"teams": teams,
	}, nil
}

func (s *Server) checkLink(w http.ResponseWriter, r *http.Request, a core.Actor, in struct{ Token string }) (any, error) {
	kind, err := s.svc.LinkKind(r.Context(), in.Token)
	if err != nil {
		return nil, err
	}
	return map[string]any{"kind": kind}, nil
}

func (s *Server) redeem(w http.ResponseWriter, r *http.Request, a core.Actor, in struct{ Token, Username, Password, Code string }) (any, error) {
	res, err := s.svc.RedeemInvitation(r.Context(), a, in.Token, in.Username, in.Password, in.Code)
	if err != nil {
		return nil, err
	}
	setSession(w, r, res.Token)
	return res, nil
}

func (s *Server) changePassword(w http.ResponseWriter, r *http.Request, a core.Actor, in struct{ Current, Next string }) (any, error) {
	if err := s.svc.ChangePassword(r.Context(), a, in.Current, in.Next); err != nil {
		return nil, err
	}
	return nil, s.rememberBrowser(w, r, a)
}

func (s *Server) setupTOTP(w http.ResponseWriter, r *http.Request, a core.Actor) (any, error) {
	secret, uri, err := s.svc.SetupTOTP(r.Context(), a)
	if err != nil {
		return nil, err
	}
	return map[string]string{"secret": secret, "uri": uri}, nil
}

func (s *Server) enableTOTP(w http.ResponseWriter, r *http.Request, a core.Actor, in struct{ Secret, Code string }) (any, error) {
	codes, err := s.svc.EnableTOTP(r.Context(), a, in.Secret, in.Code)
	if err != nil {
		return nil, err
	}
	return map[string][]string{"recoveryCodes": codes}, nil
}

func (s *Server) countRecoveryCodes(w http.ResponseWriter, r *http.Request, a core.Actor) (any, error) {
	left, err := s.svc.RecoveryCodesLeft(r.Context(), a)
	if err != nil {
		return nil, err
	}
	return map[string]int{"left": left}, nil
}

func (s *Server) createRecoveryCodes(w http.ResponseWriter, r *http.Request, a core.Actor, in struct{ Password string }) (any, error) {
	codes, err := s.svc.CreateRecoveryCodes(r.Context(), a, in.Password)
	if err != nil {
		return nil, err
	}
	return map[string][]string{"recoveryCodes": codes}, nil
}

func (s *Server) resetTOTP(w http.ResponseWriter, r *http.Request, a core.Actor, id int64) (any, error) {
	return nil, s.svc.ResetTOTP(r.Context(), a, id)
}

func (s *Server) disableTOTP(w http.ResponseWriter, r *http.Request, a core.Actor, in struct{ Password string }) (any, error) {
	return nil, s.svc.DisableTOTP(r.Context(), a, in.Password)
}

func (s *Server) listUsers(w http.ResponseWriter, r *http.Request, a core.Actor) (any, error) {
	return s.svc.ListUsers(r.Context(), a, queryInt(r, "after"), int(queryInt(r, "limit")))
}

func (s *Server) createUser(w http.ResponseWriter, r *http.Request, a core.Actor, in struct {
	Username, Password, Contact string
	IsAdmin                     bool
}) (any, error) {
	return s.svc.CreateUser(r.Context(), a, in.Username, in.Password, in.Contact, in.IsAdmin)
}

func (s *Server) updateUser(w http.ResponseWriter, r *http.Request, a core.Actor, id int64, in struct{ IsAdmin, Deactivated *bool }) (any, error) {
	if in.IsAdmin != nil {
		if err := s.svc.SetUserAdmin(r.Context(), a, id, *in.IsAdmin); err != nil {
			return nil, err
		}
	}
	if in.Deactivated != nil {
		return nil, s.svc.SetUserDeactivated(r.Context(), a, id, *in.Deactivated)
	}
	return nil, nil
}

func (s *Server) createReset(w http.ResponseWriter, r *http.Request, a core.Actor, id int64) (any, error) {
	return s.svc.CreatePasswordReset(r.Context(), a, id)
}

func (s *Server) updateProfile(w http.ResponseWriter, r *http.Request, a core.Actor, in struct{ Contact, Avatar, Bio string }) (any, error) {
	return nil, s.svc.UpdateProfile(r.Context(), a, in.Contact, in.Avatar, in.Bio)
}

func (s *Server) profile(w http.ResponseWriter, r *http.Request, a core.Actor) (any, error) {
	return s.svc.Profile(r.Context(), a, r.PathValue("username"))
}

func (s *Server) createInvitation(w http.ResponseWriter, r *http.Request, a core.Actor) (any, error) {
	return s.svc.CreateInvitation(r.Context(), a)
}

func (s *Server) listAgentTokens(w http.ResponseWriter, r *http.Request, a core.Actor) (any, error) {
	userID := a.UserID
	if r.URL.Query().Has("userId") {
		userID = queryInt(r, "userId")
	}
	return s.svc.ListAgentTokens(r.Context(), a, userID)
}

func (s *Server) issueAgentToken(w http.ResponseWriter, r *http.Request, a core.Actor, in struct{ Name string }) (any, error) {
	return s.svc.IssueAgentToken(r.Context(), a, in.Name)
}

func (s *Server) revokeAgentToken(w http.ResponseWriter, r *http.Request, a core.Actor, id int64) (any, error) {
	return nil, s.svc.RevokeAgentToken(r.Context(), a, id)
}
