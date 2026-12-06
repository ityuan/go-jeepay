package api

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/ityuan/go-jeepay/apps/admin-app/internal/iam/auth"
	"github.com/ityuan/go-jeepay/apps/admin-app/internal/iam/management"
	"github.com/ityuan/go-jeepay/apps/admin-app/internal/iam/repository"
	"github.com/ityuan/go-jeepay/pkg/database"
	"github.com/redis/go-redis/v9"
	"golang.org/x/crypto/bcrypt"
)

func TestLegacyMySQLAndVueIAMAPIs(t *testing.T) {
	dsn := os.Getenv("MYSQL_TEST_DSN")
	redisAddr := os.Getenv("REDIS_TEST_ADDR")
	if dsn == "" || redisAddr == "" {
		t.Skip("未配置 MYSQL_TEST_DSN 或 REDIS_TEST_ADDR，跳过 MySQL/Redis 联调")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()

	db, err := database.OpenMySQL(ctx, dsn, database.MySQLPoolConfig{
		MaxOpenConns: 5, MaxIdleConns: 2, MultiStatements: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	if err := database.RunAdminMigrations(ctx, db); err != nil {
		t.Fatalf("首次初始化原版 Jeepay 数据库失败：%v", err)
	}
	if err := database.RunAdminMigrations(ctx, db); err != nil {
		t.Fatalf("重复执行迁移不应失败：%v", err)
	}

	redisClient := redis.NewClient(&redis.Options{Addr: redisAddr, DB: 15})
	defer redisClient.Close()
	if err := redisClient.FlushDB(ctx).Err(); err != nil {
		t.Fatal(err)
	}

	repo := repository.NewMySQLRepository(db)
	cache := auth.NewRedisCache(redisClient)
	authService, err := auth.NewService(repo, cache, auth.Config{
		SystemType: auth.SystemManager,
		JWTSecret:  "integration-test-manager-secret-32-bytes-minimum",
	})
	if err != nil {
		t.Fatal(err)
	}
	managementService, err := management.NewService(repo, auth.SystemManager)
	if err != nil {
		t.Fatal(err)
	}
	handler := NewHandler(authService, managementService)
	mux := http.NewServeMux()
	for _, route := range handler.Routes() {
		mux.HandleFunc(route.Method+" "+serveMuxPattern(route.Path), route.Handler)
	}

	if err := cache.Set(ctx, "img_code_vue-integration", "ABCD", 60); err != nil {
		t.Fatal(err)
	}
	loginBody := map[string]string{
		"ia": base64.StdEncoding.EncodeToString([]byte("jeepay")),
		"ip": base64.StdEncoding.EncodeToString([]byte("jeepay123")),
		"vc": base64.StdEncoding.EncodeToString([]byte("ABCD")),
		"vt": base64.StdEncoding.EncodeToString([]byte("vue-integration")),
	}
	login := callJSON(mux, http.MethodPost, "/api/anon/auth/validate", "", loginBody)
	assertSuccess(t, login)
	var loginResponse struct {
		Data struct {
			IToken string `json:"iToken"`
		} `json:"data"`
	}
	if err := json.Unmarshal(login.Body.Bytes(), &loginResponse); err != nil {
		t.Fatal(err)
	}
	token := loginResponse.Data.IToken
	if token == "" {
		t.Fatal("原版 init.sql 默认超管登录没有返回 iToken")
	}

	userList := callJSON(mux, http.MethodGet, "/api/sysUsers?pageNumber=1&pageSize=10", token, nil)
	assertSuccess(t, userList)
	var userPage struct {
		Data struct {
			Records []auth.User `json:"records"`
			Total   int64       `json:"total"`
		} `json:"data"`
	}
	if err := json.Unmarshal(userList.Body.Bytes(), &userPage); err != nil {
		t.Fatal(err)
	}
	if userPage.Data.Total == 0 {
		t.Fatal("原版运营用户列表没有返回初始化超管")
	}

	createUser := callJSON(mux, http.MethodPost, "/api/sysUsers", token, map[string]any{
		"loginUsername": "vue_it_operator",
		"realname":      "Vue 联调操作员",
		"telphone":      "13900000091",
		"sex":           1,
		"userNo":        "IT-OP-0091",
		"isAdmin":       0,
		"state":         1,
	})
	assertSuccess(t, createUser)

	var userID int64
	if err := db.QueryRowContext(ctx,
		"SELECT sys_user_id FROM t_sys_user WHERE sys_type = 'MGR' AND login_username = ?",
		"vue_it_operator",
	).Scan(&userID); err != nil {
		t.Fatal(err)
	}
	var credential string
	if err := db.QueryRowContext(ctx,
		"SELECT credential FROM t_sys_user_auth WHERE user_id = ? AND identity_type = 1 AND sys_type = 'MGR'",
		userID,
	).Scan(&credential); err != nil {
		t.Fatal(err)
	}
	if err := bcrypt.CompareHashAndPassword([]byte(credential), []byte("jeepay666")); err != nil {
		t.Fatalf("新建用户默认密码未兼容 Java：%v", err)
	}

	userDetail := callJSON(mux, http.MethodGet, fmt.Sprintf("/api/sysUsers/%d", userID), token, nil)
	assertSuccess(t, userDetail)
	updateUser := callJSON(mux, http.MethodPut, fmt.Sprintf("/api/sysUsers/%d", userID), token, map[string]any{
		"realname": "Vue 联调操作员（已修改）",
	})
	assertSuccess(t, updateUser)

	roleCreate := callJSON(mux, http.MethodPost, "/api/sysRoles", token, map[string]any{
		"roleName":     "Vue 联调角色",
		"entIdListStr": `["ENT_UR_USER_LIST"]`,
	})
	assertSuccess(t, roleCreate)
	var roleID string
	if err := db.QueryRowContext(ctx,
		"SELECT role_id FROM t_sys_role WHERE sys_type = 'MGR' AND belong_info_id = '0' AND role_name = ?",
		"Vue 联调角色",
	).Scan(&roleID); err != nil {
		t.Fatal(err)
	}

	roleList := callJSON(mux, http.MethodGet, "/api/sysRoles?pageNumber=1&pageSize=10", token, nil)
	assertSuccess(t, roleList)
	roleDetail := callJSON(mux, http.MethodGet, "/api/sysRoles/"+roleID, token, nil)
	assertSuccess(t, roleDetail)

	setUserRoles := callJSON(mux, http.MethodPost, fmt.Sprintf("/api/sysUserRoleRelas/relas/%d", userID), token, map[string]any{
		"roleIdListStr": `["` + roleID + `"]`,
	})
	assertSuccess(t, setUserRoles)
	userRoleList := callJSON(mux, http.MethodGet, fmt.Sprintf("/api/sysUserRoleRelas?userId=%d&pageSize=-1", userID), token, nil)
	assertSuccess(t, userRoleList)
	roleEntList := callJSON(mux, http.MethodGet, "/api/sysRoleEntRelas?roleId="+roleID+"&pageSize=-1", token, nil)
	assertSuccess(t, roleEntList)

	menuTree := callJSON(mux, http.MethodGet, "/api/sysEnts/showTree?sysType=MGR", token, nil)
	assertSuccess(t, menuTree)
	menuDetail := callJSON(mux, http.MethodGet, "/api/sysEnts/bySysType?entId=ENT_UR_USER_LIST&sysType=MGR", token, nil)
	assertSuccess(t, menuDetail)

	roleUpdate := callJSON(mux, http.MethodPut, "/api/sysRoles/"+roleID, token, map[string]any{
		"roleName":     "Vue 联调角色",
		"entIdListStr": "[]",
	})
	assertSuccess(t, roleUpdate)

	deleteUser := callJSON(mux, http.MethodDelete, fmt.Sprintf("/api/sysUsers/%d", userID), token, nil)
	assertSuccess(t, deleteUser)
	deleteRole := callJSON(mux, http.MethodDelete, "/api/sysRoles/"+roleID, token, nil)
	assertSuccess(t, deleteRole)

	currentUser := callJSON(mux, http.MethodGet, "/api/current/user", token, nil)
	assertSuccess(t, currentUser)
}

func callJSON(mux *http.ServeMux, method, path, token string, body any) *httptest.ResponseRecorder {
	var requestBody bytes.Buffer
	if body != nil {
		_ = json.NewEncoder(&requestBody).Encode(body)
	}
	request := httptest.NewRequest(method, path, &requestBody)
	request.Header.Set("Content-Type", "application/json")
	if token != "" {
		request.Header.Set("iToken", token)
	}
	recorder := httptest.NewRecorder()
	mux.ServeHTTP(recorder, request)
	return recorder
}

func assertSuccess(t *testing.T, recorder *httptest.ResponseRecorder) {
	t.Helper()
	if recorder.Code != http.StatusOK {
		t.Fatalf("HTTP 状态码 = %d，响应 = %s", recorder.Code, recorder.Body.String())
	}
	var response struct {
		Code int    `json:"code"`
		Msg  string `json:"msg"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
		t.Fatalf("响应不是 Jeepay JSON：%v，body=%s", err, recorder.Body.String())
	}
	if response.Code != 0 {
		t.Fatalf("Jeepay 业务响应失败：code=%d msg=%s body=%s", response.Code, response.Msg, recorder.Body.String())
	}
}

func serveMuxPattern(path string) string {
	parts := strings.Split(path, "/")
	for index, part := range parts {
		if strings.HasPrefix(part, ":") {
			parts[index] = "{" + strings.TrimPrefix(part, ":") + "}"
		}
	}
	return strings.Join(parts, "/")
}
