package integration

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"uuid"

	"github.com/Marvin348/auth-service/internal/app"
	"github.com/Marvin348/auth-service/internal/tests/testutil"
	"github.com/Marvin348/auth-service/internal/transport"
	"github.com/Marvin348/auth-service/internal/user"
	"github.com/Marvin348/trest/packages/platform/httpx"
	"github.com/stretchr/testify/require"
)

func TestRegisterUserWithPassword(t *testing.T) {
	testutil.ResetDB(t, testDB)
	mux := newTestRouter()

	rec := registerUserWithPassword(t, mux, map[string]any{
		"email":    "testemail@gmail.com",
		"password": "123456789",
	})

	require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())
	require.Equal(t, "application/json", rec.Header().Get("Content-Type"))

	var response user.RegisterResponse
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &response))

	require.NotEqual(t, uuid.Nil(), response.ID)
	require.Equal(t, "testemail@gmail.com", response.Email)
	require.False(t, response.CreatedAt.IsZero())

	var saved user.User
	var passwordHash string

	err := testDB.QueryRow(context.Background(), `
		SELECT u.id, u.email, u.created_at, c.password_hash
		FROM users u
		JOIN user_credentials c ON c.user_id = u.id
		WHERE u.id = $1
	`, response.ID).Scan(&saved.ID, &saved.Email, &saved.CreatedAt, &passwordHash)

	require.NoError(t, err)
	require.Equal(t, response.ID, saved.ID)
	require.Equal(t, response.Email, saved.Email)
	require.True(t, response.CreatedAt.Equal(saved.CreatedAt))
	require.True(t, strings.HasPrefix(passwordHash, "$argon2id$"))
	require.NotEqual(t, "123456789", passwordHash)
	require.NotContains(t, rec.Body.String(), "123456789")
	require.NotContains(t, rec.Body.String(), passwordHash)
	assertRegistrationCounts(t, 1)
}

func TestRegisterUserWithPasswordNormalizesEmail(t *testing.T) {
	testutil.ResetDB(t, testDB)

	rec := registerUserWithPassword(t, newTestRouter(), map[string]any{
		"email":    "  TestEmail@GMAIL.COM \t",
		"password": "123456789",
	})
	require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())

	var response user.RegisterResponse
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &response))
	require.Equal(t, "testemail@gmail.com", response.Email)

	var email string
	require.NoError(t, testDB.QueryRow(context.Background(),
		"SELECT email FROM users WHERE id = $1", response.ID).Scan(&email))
	require.Equal(t, response.Email, email)
	assertRegistrationCounts(t, 1)
}

func TestRegisterUserWithPasswordRejectsInvalidInput(t *testing.T) {
	for _, tc := range []struct {
		name string
		body map[string]any
	}{
		{"missing email", map[string]any{"password": "123456789"}},
		{"blank email", map[string]any{"email": "   ", "password": "123456789"}},
		{"invalid email", map[string]any{"email": "not-an-email", "password": "123456789"}},
		{"email too long", map[string]any{"email": strings.Repeat("a", 255) + "@gmail.com", "password": "123456789"}},
		{"missing password", map[string]any{"email": "testemail@gmail.com"}},
		{"empty password", map[string]any{"email": "testemail@gmail.com", "password": ""}},
		{"password too short", map[string]any{"email": "testemail@gmail.com", "password": "1234567"}},
		{"password too long", map[string]any{"email": "testemail@gmail.com", "password": strings.Repeat("a", 73)}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			testutil.ResetDB(t, testDB)
			rec := registerUserWithPassword(t, newTestRouter(), tc.body)
			require.Equal(t, http.StatusBadRequest, rec.Code, rec.Body.String())

			var response httpx.ErrorResponse
			require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &response))
			require.Equal(t, "VALIDATION_ERROR", response.Error.Code)
			assertRegistrationCounts(t, 0)
		})
	}
}

func TestRegisterUserWithPasswordRejectsInvalidJSON(t *testing.T) {
	for _, tc := range []struct {
		name string
		body string
	}{
		{"empty body", ""},
		{"malformed JSON", `{"email":`},
		{"wrong field type", `{"email":42,"password":"123456789"}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			testutil.ResetDB(t, testDB)
			req := httptest.NewRequest(http.MethodPost, "/auth/register", strings.NewReader(tc.body))
			req.Header.Set("Content-Type", "application/json")
			rec := httptest.NewRecorder()
			newTestRouter().ServeHTTP(rec, req)
			require.Equal(t, http.StatusBadRequest, rec.Code, rec.Body.String())

			var response httpx.ErrorResponse
			require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &response))
			require.Equal(t, "VALIDATION_ERROR", response.Error.Code)
			require.Equal(t, "Invalid JSON body", response.Error.Message)
			assertRegistrationCounts(t, 0)
		})
	}
}

func TestRegisterUserWithPasswordAcceptsPasswordBoundaries(t *testing.T) {
	for _, tc := range []struct {
		name   string
		length int
	}{
		{"minimum length", 8},
		{"maximum length", 72},
	} {
		t.Run(tc.name, func(t *testing.T) {
			testutil.ResetDB(t, testDB)
			rec := registerUserWithPassword(t, newTestRouter(), map[string]any{
				"email":    "testemail@gmail.com",
				"password": strings.Repeat("a", tc.length),
			})
			require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())
			assertRegistrationCounts(t, 1)
		})
	}
}

func TestRegisterUserWithPasswordRejectsDuplicateEmail(t *testing.T) {
	testutil.ResetDB(t, testDB)
	mux := newTestRouter()

	first := registerUserWithPassword(t, mux, map[string]any{
		"email":    "testemail@gmail.com",
		"password": "first-password",
	})
	require.Equal(t, http.StatusCreated, first.Code, first.Body.String())

	var originalHash string
	require.NoError(t, testDB.QueryRow(context.Background(),
		"SELECT password_hash FROM user_credentials").Scan(&originalHash))

	duplicate := registerUserWithPassword(t, mux, map[string]any{
		"email":    "  TestEmail@GMAIL.COM  ",
		"password": "different-password",
	})
	require.Equal(t, http.StatusConflict, duplicate.Code, duplicate.Body.String())

	var response httpx.ErrorResponse
	require.NoError(t, json.Unmarshal(duplicate.Body.Bytes(), &response))
	require.Equal(t, "CONFLICT", response.Error.Code)
	require.Equal(t, "Email already exists", response.Error.Message)
	assertRegistrationCounts(t, 1)

	var savedHash string
	require.NoError(t, testDB.QueryRow(context.Background(),
		"SELECT password_hash FROM user_credentials").Scan(&savedHash))
	require.Equal(t, originalHash, savedHash)
}

func TestRegisterUserWithPasswordHandlesConcurrentDuplicateEmail(t *testing.T) {
	testutil.ResetDB(t, testDB)
	mux := newTestRouter()
	start := make(chan struct{})
	responses := make(chan *httptest.ResponseRecorder, 2)

	for i := 0; i < 2; i++ {
		req := httptest.NewRequest(http.MethodPost, "/auth/register",
			strings.NewReader(`{"email":"testemail@gmail.com","password":"123456789"}`))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()

		go func() {
			<-start
			mux.ServeHTTP(rec, req)
			responses <- rec
		}()
	}
	close(start)

	first, second := <-responses, <-responses
	require.ElementsMatch(t,
		[]int{http.StatusCreated, http.StatusConflict},
		[]int{first.Code, second.Code},
		"responses: %s / %s", first.Body.String(), second.Body.String())
	assertRegistrationCounts(t, 1)
}

func TestRegisterUserWithPasswordRollsBackWhenCredentialsFail(t *testing.T) {
	testutil.ResetDB(t, testDB)
	mux := newTestRouter()
	ctx := context.Background()

	// Force the second INSERT to fail after the user has been inserted.
	_, err := testDB.Exec(ctx, `
		ALTER TABLE user_credentials
		ADD CONSTRAINT registration_test_failure CHECK (false)
	`)
	require.NoError(t, err)
	t.Cleanup(func() {
		_, err := testDB.Exec(ctx, "ALTER TABLE user_credentials DROP CONSTRAINT IF EXISTS registration_test_failure")
		require.NoError(t, err)
	})

	body := map[string]any{"email": "testemail@gmail.com", "password": "123456789"}
	failed := registerUserWithPassword(t, mux, body)
	require.Equal(t, http.StatusInternalServerError, failed.Code, failed.Body.String())

	var response httpx.ErrorResponse
	require.NoError(t, json.Unmarshal(failed.Body.Bytes(), &response))
	require.Equal(t, "INTERNAL_ERROR", response.Error.Code)
	require.Equal(t, "Internal server error", response.Error.Message)
	assertRegistrationCounts(t, 0)

	_, err = testDB.Exec(ctx, "ALTER TABLE user_credentials DROP CONSTRAINT registration_test_failure")
	require.NoError(t, err)

	retry := registerUserWithPassword(t, mux, body)
	require.Equal(t, http.StatusCreated, retry.Code, retry.Body.String())
	assertRegistrationCounts(t, 1)
}

func assertRegistrationCounts(t *testing.T, want int) {
	t.Helper()
	var users, credentials int
	err := testDB.QueryRow(context.Background(), `
		SELECT (SELECT count(*) FROM users),
		       (SELECT count(*) FROM user_credentials)
	`).Scan(&users, &credentials)
	require.NoError(t, err)
	require.Equal(t, want, users, "users row count")
	require.Equal(t, want, credentials, "user_credentials row count")
}

func registerUserWithPassword(
	t *testing.T,
	mux http.Handler,
	body map[string]any,
) *httptest.ResponseRecorder {
	t.Helper()

	jsonBody, err := json.Marshal(body)
	require.NoError(t, err)

	req := httptest.NewRequest(
		http.MethodPost,
		"/auth/register",
		bytes.NewReader(jsonBody),
	)
	req.Header.Set("Content-Type", "application/json")

	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	return rec
}

func newTestRouter() http.Handler {
	mux := http.NewServeMux()
	// Registration does not create sessions, so these tests need no Redis.
	app.RegisterRoutes(mux, testDB, nil, false, []byte(testOAuthGlobalSecret), "")
	return transport.CSRF(mux)
}
