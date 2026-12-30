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
	s.handle("POST /api/instance/bootstrap", s.bootstrap)
	s.handle("GET /api/instance/status", s.getInstanceStatus)
	s.handle("GET /api/instance/updates", s.getUpdates)
	s.handle("POST /api/instance/updates", s.installUpdate)
	s.handle("PUT /api/instance/updates", s.setUpdates)
	s.handle("POST /api/instance/updates/check", s.checkUpdates)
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
	s.handle("POST /api/auth/link", s.checkLink)
	s.handle("POST /api/auth/redeem", s.redeem)
	s.handle("POST /api/auth/password", s.changePassword)
	s.handle("POST /api/auth/totp/setup", s.setupTOTP)
	s.handle("POST /api/auth/totp/enable", s.enableTOTP)
	s.handle("POST /api/auth/totp/disable", s.disableTOTP)
	s.handle("GET /api/auth/totp/recovery-codes", s.countRecoveryCodes)
	s.handle("POST /api/auth/totp/recovery-codes", s.createRecoveryCodes)

	s.handle("GET /api/users", s.listUsers)
	s.handle("GET /api/users/{username}/profile", s.profile)
	s.handle("POST /api/users", s.createUser)
	s.handle("PATCH /api/users/{id}", s.updateUser)
	s.handle("POST /api/users/{id}/reset", s.createReset)
	s.handle("DELETE /api/users/{id}/totp", s.resetTOTP)
	s.handle("PATCH /api/profile", s.updateProfile)
	s.handle("POST /api/invitations", s.createInvitation)
	s.handle("GET /api/agent-tokens", s.listAgentTokens)
	s.handle("POST /api/agent-tokens", s.issueAgentToken)
	s.handle("DELETE /api/agent-tokens/{id}", s.revokeAgentToken)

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

	s.handle("GET /api/teams/{id}/board", s.board)
	s.handle("GET /api/teams/{id}/board/{stateId}", s.boardColumn)
	s.handle("GET /api/teams/{id}/backlog", s.backlog)
	s.handle("GET /api/teams/{id}/views", s.listViews)
	s.handle("POST /api/views", s.createView)
	s.handle("PATCH /api/views/{id}", s.updateView)
	s.handle("DELETE /api/views/{id}", s.deleteView)
	s.handle("GET /api/buckets", s.bucketIndex)
	s.handle("GET /api/buckets/states", s.bucketStates)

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
	s.handle("GET /api/items/{id}/history", s.itemHistory)
	s.handle("PATCH /api/comments/{id}", s.updateComment)
	s.handle("DELETE /api/comments/{id}", s.deleteComment)
	s.handle("POST /api/images", s.uploadImage)
	s.handle("GET /api/images/{id}", s.getImage)
	s.handle("GET /{identifier}/media/{filename}", s.getMedium)
	s.handle("GET /api/items/{id}/media", s.gallery)
	s.handle("GET /api/unassigned-media", s.gallery)
	s.handle("POST /api/items/{id}/media", s.reserveMedium)
	s.handle("PUT /api/uploads/{id}", s.uploadMedium)
	s.handle("POST /api/media/delete", s.deleteMedia)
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
	s.handle("POST /api/forges", s.addForge)
	s.handle("PATCH /api/forges/{id}", s.setForgeToken)
	s.handle("DELETE /api/forges/{id}", s.deleteForge)
	s.handle("POST /api/forges/{id}/secret", s.rotateForgeSecret)
	s.handle("POST /api/forges/{id}/sync", s.syncForge)
	s.handle("POST /api/forges/{id}/webhook", s.forgeWebhook)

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

func (s *Server) setThemes(w http.ResponseWriter, r *http.Request, a core.Actor) (any, error) {
	var in store.ThemeSettings
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	return nil, s.svc.SetThemeSettings(r.Context(), a, r.PathValue("scope"), in)
}

func (s *Server) setAppearance(w http.ResponseWriter, r *http.Request, a core.Actor) (any, error) {
	var in core.AppearancePatch
	if err := decode(r, &in); err != nil {
		return nil, err
	}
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

func (s *Server) checkLink(w http.ResponseWriter, r *http.Request, a core.Actor) (any, error) {
	var in struct{ Token string }
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	kind, err := s.svc.LinkKind(r.Context(), in.Token)
	if err != nil {
		return nil, err
	}
	return map[string]any{"kind": kind}, nil
}

func (s *Server) redeem(w http.ResponseWriter, r *http.Request, a core.Actor) (any, error) {
	var in struct{ Token, Username, Password, Code string }
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	res, err := s.svc.RedeemInvitation(r.Context(), a, in.Token, in.Username, in.Password, in.Code)
	if err != nil {
		return nil, err
	}
	setSession(w, r, res.Token)
	return res, nil
}

func (s *Server) changePassword(w http.ResponseWriter, r *http.Request, a core.Actor) (any, error) {
	var in struct{ Current, Next string }
	if err := decode(r, &in); err != nil {
		return nil, err
	}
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

func (s *Server) enableTOTP(w http.ResponseWriter, r *http.Request, a core.Actor) (any, error) {
	var in struct{ Secret, Code string }
	if err := decode(r, &in); err != nil {
		return nil, err
	}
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

func (s *Server) createRecoveryCodes(w http.ResponseWriter, r *http.Request, a core.Actor) (any, error) {
	var in struct{ Password string }
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	codes, err := s.svc.CreateRecoveryCodes(r.Context(), a, in.Password)
	if err != nil {
		return nil, err
	}
	return map[string][]string{"recoveryCodes": codes}, nil
}

func (s *Server) resetTOTP(w http.ResponseWriter, r *http.Request, a core.Actor) (any, error) {
	id, err := pathID(r, "id")
	if err != nil {
		return nil, err
	}
	return nil, s.svc.ResetTOTP(r.Context(), a, id)
}

func (s *Server) disableTOTP(w http.ResponseWriter, r *http.Request, a core.Actor) (any, error) {
	var in struct{ Password string }
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	return nil, s.svc.DisableTOTP(r.Context(), a, in.Password)
}

func (s *Server) listUsers(w http.ResponseWriter, r *http.Request, a core.Actor) (any, error) {
	return s.svc.ListUsers(r.Context(), a, queryInt(r, "after"), int(queryInt(r, "limit")))
}

func (s *Server) createUser(w http.ResponseWriter, r *http.Request, a core.Actor) (any, error) {
	var in struct {
		Username, Password, Contact string
		IsAdmin                     bool
	}
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	return s.svc.CreateUser(r.Context(), a, in.Username, in.Password, in.Contact, in.IsAdmin)
}

func (s *Server) updateUser(w http.ResponseWriter, r *http.Request, a core.Actor) (any, error) {
	id, err := pathID(r, "id")
	if err != nil {
		return nil, err
	}
	var in struct{ IsAdmin, Deactivated *bool }
	if err := decode(r, &in); err != nil {
		return nil, err
	}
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

func (s *Server) createReset(w http.ResponseWriter, r *http.Request, a core.Actor) (any, error) {
	id, err := pathID(r, "id")
	if err != nil {
		return nil, err
	}
	return s.svc.CreatePasswordReset(r.Context(), a, id)
}

func (s *Server) updateProfile(w http.ResponseWriter, r *http.Request, a core.Actor) (any, error) {
	var in struct{ Contact, Avatar, Bio string }
	if err := decode(r, &in); err != nil {
		return nil, err
	}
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
