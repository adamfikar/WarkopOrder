package auth

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"warkoporder/internal/audit"
	"warkoporder/internal/platform/database"
	"warkoporder/internal/platform/httpserver"
	"warkoporder/internal/platform/security"
)

const SessionCookieName = "warkop_session"

type ctxKey string

const principalCtxKey ctxKey = "auth_principal"

type Principal struct {
	UserID      uuid.UUID `json:"user_id"`
	Username    string    `json:"username"`
	FullName    string    `json:"full_name"`
	RoleCode    string    `json:"role_code"`
	RoleName    string    `json:"role_name"`
	Permissions []string  `json:"permissions"`
	SessionID   uuid.UUID `json:"-"`
}

func (p Principal) HasPermission(code string) bool {
	for _, perm := range p.Permissions {
		if perm == code {
			return true
		}
	}
	return false
}

type LoginRequest struct {
	Username string `json:"username" validate:"required,min=2,max=64"`
	Password string `json:"password" validate:"required,min=4,max=128"`
}

type LoginResponse struct {
	User      Principal `json:"user"`
	ExpiresAt time.Time `json:"expires_at"`
}

type userRecord struct {
	ID           uuid.UUID
	Username     string
	FullName     string
	PasswordHash string
	RoleCode     string
	RoleName     string
	IsActive     bool
}

type Repository struct{}

func NewRepository() *Repository {
	return &Repository{}
}

func (r *Repository) FindUserByUsername(ctx context.Context, db database.DBTX, username string) (userRecord, error) {
	var u userRecord
	err := db.QueryRow(ctx, `
		SELECT u.id, u.username, u.full_name, u.password_hash, ro.code, ro.name, u.is_active
		FROM user_profiles u
		JOIN roles ro ON ro.id = u.role_id
		WHERE LOWER(u.username) = LOWER($1)
	`, username).Scan(&u.ID, &u.Username, &u.FullName, &u.PasswordHash, &u.RoleCode, &u.RoleName, &u.IsActive)
	return u, err
}

func (r *Repository) GetPermissionsByRoleCode(ctx context.Context, db database.DBTX, roleCode string) ([]string, error) {
	rows, err := db.Query(ctx, `
		SELECT p.code
		FROM permissions p
		JOIN role_permissions rp ON rp.permission_id = p.id
		JOIN roles ro ON ro.id = rp.role_id
		WHERE ro.code = $1
		ORDER BY p.code
	`, roleCode)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var perms []string
	for rows.Next() {
		var code string
		if err := rows.Scan(&code); err != nil {
			return nil, err
		}
		perms = append(perms, code)
	}
	return perms, rows.Err()
}

func (r *Repository) CreateSession(ctx context.Context, db database.DBTX, userID uuid.UUID, tokenHash string, expiresAt time.Time, ua, ip string) (uuid.UUID, error) {
	var sessionID uuid.UUID
	err := db.QueryRow(ctx, `
		INSERT INTO auth_sessions (user_id, token_hash, expires_at, user_agent, ip_address)
		VALUES ($1, $2, $3, $4, $5)
		RETURNING id
	`, userID, tokenHash, expiresAt, ua, ip).Scan(&sessionID)
	if err != nil {
		return uuid.Nil, err
	}
	_, _ = db.Exec(ctx, `UPDATE user_profiles SET last_login_at = NOW(), updated_at = NOW() WHERE id = $1`, userID)
	return sessionID, nil
}

func (r *Repository) FindActiveSession(ctx context.Context, db database.DBTX, tokenHash string) (Principal, error) {
	var p Principal
	err := db.QueryRow(ctx, `
		SELECT s.id, u.id, u.username, u.full_name, ro.code, ro.name
		FROM auth_sessions s
		JOIN user_profiles u ON u.id = s.user_id
		JOIN roles ro ON ro.id = u.role_id
		WHERE s.token_hash = $1
		  AND s.revoked_at IS NULL
		  AND s.expires_at > NOW()
		  AND u.is_active = TRUE
	`, tokenHash).Scan(&p.SessionID, &p.UserID, &p.Username, &p.FullName, &p.RoleCode, &p.RoleName)
	if err != nil {
		return p, err
	}
	perms, err := r.GetPermissionsByRoleCode(ctx, db, p.RoleCode)
	if err != nil {
		return p, err
	}
	p.Permissions = perms
	return p, nil
}

func (r *Repository) RevokeSession(ctx context.Context, db database.DBTX, sessionID uuid.UUID) error {
	_, err := db.Exec(ctx, `UPDATE auth_sessions SET revoked_at = NOW() WHERE id = $1`, sessionID)
	return err
}

// SeedDefaultStaff ensures initial dev/staff accounts exist with Argon2id hashes (idempotent per username).
func (r *Repository) SeedDefaultStaff(ctx context.Context, db database.DBTX) error {
	defaults := []struct {
		username string
		fullName string
		password string
		roleCode string
	}{
		{"dev", "Developer Superadmin", "dev12345", "DEVELOPER"},
		{"owner", "Owner Warkop", "owner123", "OWNER"},
		{"kasir", "Budi Kasir", "kasir123", "CASHIER"},
		{"dapur", "Siti Dapur", "dapur123", "KITCHEN"},
	}

	for _, d := range defaults {
		var exists bool
		if err := db.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM user_profiles WHERE LOWER(username) = LOWER($1))`, d.username).Scan(&exists); err != nil {
			return err
		}
		if exists {
			continue
		}
		hash, err := security.HashPassword(d.password)
		if err != nil {
			return err
		}
		_, err = db.Exec(ctx, `
			INSERT INTO user_profiles (username, full_name, password_hash, role_id)
			SELECT $1, $2, $3, r.id FROM roles r WHERE r.code = $4
			ON CONFLICT (username) DO NOTHING
		`, d.username, d.fullName, hash, d.roleCode)
		if err != nil {
			return err
		}
	}
	return nil
}

type Service struct {
	txm        *database.TxManager
	repo       *Repository
	audit      *audit.Recorder
	sessionTTL time.Duration
}

func NewService(txm *database.TxManager, repo *Repository, auditRec *audit.Recorder, sessionTTL time.Duration) *Service {
	return &Service{txm: txm, repo: repo, audit: auditRec, sessionTTL: sessionTTL}
}

func (s *Service) Login(ctx context.Context, req LoginRequest, ua, ip, corrID string) (LoginResponse, string, error) {
	u, err := s.repo.FindUserByUsername(ctx, s.txm.Pool(), strings.TrimSpace(req.Username))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return LoginResponse{}, "", httpserver.NewAppError(http.StatusUnauthorized, "INVALID_CREDENTIALS", "Username atau password salah.")
		}
		return LoginResponse{}, "", err
	}
	if !u.IsActive {
		return LoginResponse{}, "", httpserver.NewAppError(http.StatusForbidden, "ACCOUNT_DISABLED", "Akun staf dinonaktifkan. Hubungi Owner.")
	}

	ok, err := security.VerifyPassword(req.Password, u.PasswordHash)
	if err != nil || !ok {
		return LoginResponse{}, "", httpserver.NewAppError(http.StatusUnauthorized, "INVALID_CREDENTIALS", "Username atau password salah.")
	}

	rawToken, err := security.GenerateRandomToken(32)
	if err != nil {
		return LoginResponse{}, "", err
	}
	tokenHash := security.HashToken(rawToken)
	expiresAt := time.Now().UTC().Add(s.sessionTTL)

	var principal Principal
	err = s.txm.WithTx(ctx, func(tx pgx.Tx) error {
		sessionID, err := s.repo.CreateSession(ctx, tx, u.ID, tokenHash, expiresAt, ua, ip)
		if err != nil {
			return err
		}
		perms, err := s.repo.GetPermissionsByRoleCode(ctx, tx, u.RoleCode)
		if err != nil {
			return err
		}
		principal = Principal{
			UserID:      u.ID,
			Username:    u.Username,
			FullName:    u.FullName,
			RoleCode:    u.RoleCode,
			RoleName:    u.RoleName,
			Permissions: perms,
			SessionID:   sessionID,
		}
		return s.audit.RecordAudit(ctx, tx, audit.Entry{
			ActorType:     "STAFF",
			ActorID:       &u.ID,
			Action:        "auth.login",
			EntityType:    "auth_session",
			EntityID:      sessionID.String(),
			Source:        "STAFF_LOGIN",
			CorrelationID: corrID,
		})
	})
	if err != nil {
		return LoginResponse{}, "", err
	}

	return LoginResponse{User: principal, ExpiresAt: expiresAt}, rawToken, nil
}

func (s *Service) Authenticate(ctx context.Context, rawToken string) (Principal, error) {
	if strings.TrimSpace(rawToken) == "" {
		return Principal{}, httpserver.NewAppError(http.StatusUnauthorized, "UNAUTHORIZED", "Sesi login diperlukan.")
	}
	tokenHash := security.HashToken(rawToken)
	p, err := s.repo.FindActiveSession(ctx, s.txm.Pool(), tokenHash)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return Principal{}, httpserver.NewAppError(http.StatusUnauthorized, "SESSION_EXPIRED", "Sesi login tidak valid atau telah berakhir.")
		}
		return Principal{}, err
	}
	return p, nil
}

func (s *Service) Logout(ctx context.Context, p Principal, corrID string) error {
	return s.txm.WithTx(ctx, func(tx pgx.Tx) error {
		if err := s.repo.RevokeSession(ctx, tx, p.SessionID); err != nil {
			return err
		}
		return s.audit.RecordAudit(ctx, tx, audit.Entry{
			ActorType:     "STAFF",
			ActorID:       &p.UserID,
			Action:        "auth.logout",
			EntityType:    "auth_session",
			EntityID:      p.SessionID.String(),
			Source:        "STAFF_LOGOUT",
			CorrelationID: corrID,
		})
	})
}

type Handler struct {
	svc          *Service
	cookieSecure bool
}

func NewHandler(svc *Service, cookieSecure bool) *Handler {
	return &Handler{svc: svc, cookieSecure: cookieSecure}
}

func (h *Handler) Login(w http.ResponseWriter, r *http.Request) {
	var req LoginRequest
	if err := httpserver.DecodeAndValidate(r, &req); err != nil {
		httpserver.HandleError(w, r, err)
		return
	}

	resp, rawToken, err := h.svc.Login(r.Context(), req, r.UserAgent(), r.RemoteAddr, httpserver.CorrelationID(r.Context()))
	if err != nil {
		httpserver.HandleError(w, r, err)
		return
	}

	http.SetCookie(w, &http.Cookie{
		Name:     SessionCookieName,
		Value:    rawToken,
		Path:     "/",
		Expires:  resp.ExpiresAt,
		HttpOnly: true,
		Secure:   h.cookieSecure,
		SameSite: http.SameSiteLaxMode,
	})
	httpserver.WriteJSON(w, r, http.StatusOK, resp)
}

func (h *Handler) Me(w http.ResponseWriter, r *http.Request) {
	p, ok := PrincipalFromContext(r.Context())
	if !ok {
		httpserver.WriteError(w, r, http.StatusUnauthorized, "UNAUTHORIZED", "Sesi login diperlukan.", nil)
		return
	}
	httpserver.WriteJSON(w, r, http.StatusOK, p)
}

func (h *Handler) Logout(w http.ResponseWriter, r *http.Request) {
	if p, ok := PrincipalFromContext(r.Context()); ok {
		_ = h.svc.Logout(r.Context(), p, httpserver.CorrelationID(r.Context()))
	}
	http.SetCookie(w, &http.Cookie{
		Name:     SessionCookieName,
		Value:    "",
		Path:     "/",
		MaxAge:   -1,
		HttpOnly: true,
		Secure:   h.cookieSecure,
		SameSite: http.SameSiteLaxMode,
	})
	httpserver.WriteJSON(w, r, http.StatusOK, map[string]bool{"logged_out": true})
}

// Middleware: RequireAuth validates the HTTP-only session cookie or Bearer token.
func (h *Handler) RequireAuth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		token := ""
		if c, err := r.Cookie(SessionCookieName); err == nil {
			token = c.Value
		}
		if token == "" {
			if authHdr := r.Header.Get("Authorization"); strings.HasPrefix(authHdr, "Bearer ") {
				token = strings.TrimPrefix(authHdr, "Bearer ")
			}
		}

		p, err := h.svc.Authenticate(r.Context(), token)
		if err != nil {
			httpserver.HandleError(w, r, err)
			return
		}
		ctx := context.WithValue(r.Context(), principalCtxKey, p)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

// Middleware: RequirePermission checks fine-grained RBAC permissions on the server.
func (h *Handler) RequirePermission(permissionCode string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			p, ok := PrincipalFromContext(r.Context())
			if !ok {
				httpserver.WriteError(w, r, http.StatusUnauthorized, "UNAUTHORIZED", "Sesi login diperlukan.", nil)
				return
			}
			if !p.HasPermission(permissionCode) {
				httpserver.WriteError(w, r, http.StatusForbidden, "FORBIDDEN", "Anda tidak memiliki izin untuk aksi ini.", nil)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

// Middleware: RequireRole restricts an endpoint to specific staff roles (AC-17).
// DEVELOPER acts as superadmin across all staff areas.
func (h *Handler) RequireRole(roles ...string) func(http.Handler) http.Handler {
	allowed := make(map[string]bool, len(roles)+1)
	allowed["DEVELOPER"] = true
	for _, r := range roles {
		allowed[r] = true
	}
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			p, ok := PrincipalFromContext(r.Context())
			if !ok {
				httpserver.WriteError(w, r, http.StatusUnauthorized, "UNAUTHORIZED", "Sesi login diperlukan.", nil)
				return
			}
			if !allowed[p.RoleCode] {
				httpserver.WriteError(w, r, http.StatusForbidden, "FORBIDDEN_ROLE", "Role Anda tidak memiliki akses ke area ini.", nil)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

func PrincipalFromContext(ctx context.Context) (Principal, bool) {
	p, ok := ctx.Value(principalCtxKey).(Principal)
	return p, ok
}
