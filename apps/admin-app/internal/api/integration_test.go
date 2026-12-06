package api

import (
	"bytes"
	"context"
	"database/sql"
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
	mysql "github.com/go-sql-driver/mysql"
	"github.com/redis/go-redis/v9"
	"golang.org/x/crypto/bcrypt"
)

func TestLegacyMySQLAndVueIAMAPIs(t *testing.T) {
	dsn := os.Getenv("MYSQL_TEST_DSN")
	redisAddr := os.Getenv("REDIS_TEST_ADDR")
	if dsn == "" || redisAddr == "" {
		t.Skip("未配置 MYSQL_TEST_DSN 或 REDIS_TEST_ADDR，跳过 MySQL/Redis 联调")
	}
	mysqlConfig, err := mysql.ParseDSN(dsn)
	if err != nil {
		t.Fatalf("MYSQL_TEST_DSN 格式错误：%v", err)
	}
	if !strings.HasSuffix(strings.ToLower(mysqlConfig.DBName), "_test") {
		t.Fatalf("集成测试只允许连接名称以 _test 结尾的数据库，当前为 %q", mysqlConfig.DBName)
	}
	if !strings.HasPrefix(redisAddr, "127.0.0.1:") && !strings.HasPrefix(redisAddr, "localhost:") {
		t.Fatalf("集成测试只允许连接本机 Redis，当前地址为 %q", redisAddr)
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
	if err := database.RunLegacyPatchMigrations(ctx, db, "3.1.0"); err == nil {
		t.Fatal("全新 init.sql 数据库必须拒绝执行历史 patch.sql")
	}
	if err := cleanupIAMIntegrationFixtures(ctx, db); err != nil {
		t.Fatalf("清理上次集成测试数据失败：%v", err)
	}

	redisClient := redis.NewClient(&redis.Options{Addr: redisAddr, DB: 15})
	defer redisClient.Close()
	defer redisClient.FlushDB(ctx)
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
	profileUpdate := callJSON(mux, http.MethodPut, "/api/current/user", token, map[string]any{
		"realname":  "Jeepay 集成超管",
		"avatarUrl": "avatar-test",
		"sex":       1,
	})
	assertSuccess(t, profileUpdate)
	currentUser = callJSON(mux, http.MethodGet, "/api/current/user", token, nil)
	assertSuccess(t, currentUser)
	if !bytes.Contains(currentUser.Body.Bytes(), []byte("Jeepay 集成超管")) {
		t.Fatalf("个人资料更新后 Redis 会话未刷新：%s", currentUser.Body.String())
	}

	merchantClient := redis.NewClient(&redis.Options{Addr: redisAddr, DB: 14})
	defer merchantClient.Close()
	if err := merchantClient.FlushDB(ctx).Err(); err != nil {
		t.Fatal(err)
	}
	for _, merchant := range []string{"MCH_IT_SCOPE_A", "MCH_IT_SCOPE_B"} {
		if _, err := db.ExecContext(ctx,
			"INSERT INTO t_mch_info (mch_no, mch_name, mch_short_name, type, state) VALUES (?, ?, ?, 1, 1)",
			merchant, merchant, merchant,
		); err != nil {
			t.Fatal(err)
		}
	}
	merchantManagement, err := management.NewService(repo, auth.SystemMerchant)
	if err != nil {
		t.Fatal(err)
	}
	merchantAdminSession := &auth.Session{User: auth.User{
		SysUserID: 801, SysType: auth.SystemMerchant, BelongInfoID: "MCH_IT_SCOPE_A", IsAdmin: 1,
	}}
	sex := int8(1)
	merchantUserID, err := merchantManagement.CreateUser(ctx, merchantAdminSession, management.UserCreateRequest{
		LoginUsername: "vue_it_merchant",
		Realname:      "商户联调操作员",
		Telphone:      "13900000092",
		Sex:           &sex,
		UserNo:        "IT-MCH-0092",
		IsAdmin:       1,
		State:         1,
	})
	if err != nil {
		t.Fatalf("创建商户操作员失败：%v", err)
	}
	if _, err := merchantManagement.CreateUser(ctx, &auth.Session{User: auth.User{
		SysUserID: 802, SysType: auth.SystemMerchant, BelongInfoID: "MCH_IT_SCOPE_B", IsAdmin: 1,
	}}, management.UserCreateRequest{
		LoginUsername: "vue_it_other_merchant",
		Realname:      "其他商户操作员",
		Telphone:      "13900000093",
		Sex:           &sex,
		UserNo:        "IT-MCH-0093",
		IsAdmin:       1,
		State:         1,
	}); err != nil {
		t.Fatalf("创建隔离范围测试用户失败：%v", err)
	}
	var merchantMenuID string
	if err := db.QueryRowContext(ctx,
		"SELECT ent_id FROM t_sys_entitlement WHERE sys_type = 'MCH' AND ent_type = 'ML' AND state = 1 ORDER BY ent_sort LIMIT 1",
	).Scan(&merchantMenuID); err != nil {
		t.Fatal(err)
	}
	merchantEntIDs, _ := json.Marshal([]string{merchantMenuID, "ENT_UR_USER_LIST"})
	merchantRoleID, err := merchantManagement.CreateRole(ctx, merchantAdminSession, management.RoleWriteRequest{
		RoleName: "商户联调角色", EntIDListStr: string(merchantEntIDs),
	}, true)
	if err != nil {
		t.Fatalf("创建商户角色失败：%v", err)
	}
	if err := merchantManagement.SetUserRoles(ctx, merchantAdminSession, merchantUserID, []string{merchantRoleID}); err != nil {
		t.Fatalf("分配商户角色失败：%v", err)
	}

	merchantAuth, err := auth.NewService(repo, auth.NewRedisCache(merchantClient), auth.Config{
		SystemType: auth.SystemMerchant,
		JWTSecret:  "integration-test-merchant-secret-32-bytes-minimum",
	})
	if err != nil {
		t.Fatal(err)
	}
	merchantHandler := NewHandler(merchantAuth, merchantManagement)
	merchantMux := http.NewServeMux()
	for _, route := range merchantHandler.Routes() {
		merchantMux.HandleFunc(route.Method+" "+serveMuxPattern(route.Path), route.Handler)
	}
	merchantCache := auth.NewRedisCache(merchantClient)
	if err := merchantCache.Set(ctx, "img_code_merchant-integration", "MNOP", 60); err != nil {
		t.Fatal(err)
	}
	merchantLoginBody := map[string]string{
		"ia": base64.StdEncoding.EncodeToString([]byte("vue_it_merchant")),
		"ip": base64.StdEncoding.EncodeToString([]byte("jeepay666")),
		"vc": base64.StdEncoding.EncodeToString([]byte("MNOP")),
		"vt": base64.StdEncoding.EncodeToString([]byte("merchant-integration")),
	}
	merchantLogin := callJSON(merchantMux, http.MethodPost, "/api/anon/auth/validate", "", merchantLoginBody)
	assertSuccess(t, merchantLogin)
	var merchantLoginResponse struct {
		Data struct {
			IToken string `json:"iToken"`
		} `json:"data"`
	}
	if err := json.Unmarshal(merchantLogin.Body.Bytes(), &merchantLoginResponse); err != nil {
		t.Fatal(err)
	}
	merchantToken := merchantLoginResponse.Data.IToken
	if merchantToken == "" {
		t.Fatal("商户平台登录没有返回 iToken")
	}
	merchantUsers := callJSON(merchantMux, http.MethodGet, "/api/sysUsers?pageNumber=1&pageSize=10", merchantToken, nil)
	assertSuccess(t, merchantUsers)
	if !bytes.Contains(merchantUsers.Body.Bytes(), []byte("vue_it_merchant")) ||
		bytes.Contains(merchantUsers.Body.Bytes(), []byte("vue_it_other_merchant")) {
		t.Fatalf("商户用户列表没有正确隔离 belongInfoId：%s", merchantUsers.Body.String())
	}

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

func cleanupIAMIntegrationFixtures(ctx context.Context, db *sql.DB) error {
	userNames := []string{"vue_it_operator", "vue_it_merchant", "vue_it_other_merchant"}
	for _, statement := range []string{
		`DELETE FROM t_sys_user_role_rela
		 WHERE user_id IN (SELECT sys_user_id FROM t_sys_user WHERE login_username IN (?, ?, ?))`,
		`DELETE FROM t_sys_user_auth
		 WHERE user_id IN (SELECT sys_user_id FROM t_sys_user WHERE login_username IN (?, ?, ?))`,
		`DELETE FROM t_sys_user WHERE login_username IN (?, ?, ?)`,
		`DELETE FROM t_sys_role_ent_rela
		 WHERE role_id IN (SELECT role_id FROM t_sys_role WHERE role_name IN (?, ?))`,
		`DELETE FROM t_sys_role WHERE role_name IN (?, ?)`,
		`DELETE FROM t_mch_info WHERE mch_no IN (?, ?)`,
	} {
		var args []interface{}
		if strings.Contains(statement, "?, ?, ?") {
			args = []interface{}{userNames[0], userNames[1], userNames[2]}
		} else if strings.Contains(statement, "?, ?") {
			args = []interface{}{"Vue 联调角色", "商户联调角色"}
			if strings.Contains(statement, "mch_no") {
				args = []interface{}{"MCH_IT_SCOPE_A", "MCH_IT_SCOPE_B"}
			}
		}
		if _, err := db.ExecContext(ctx, statement, args...); err != nil {
			return err
		}
	}
	return nil
}
