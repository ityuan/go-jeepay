package management

import (
	"context"
	"encoding/base64"
	"testing"

	"github.com/ityuan/go-jeepay/apps/admin-app/internal/iam/auth"
	"golang.org/x/crypto/bcrypt"
)

type fakeRepository struct {
	Repository
	createdUser     auth.User
	passwordHash    string
	salt            string
	updatedUserID   int64
	updatedPassword string
	assignedUserID  int64
	assignedRoles   []string
	menus           []auth.Menu
	listedSysType   string
}

func (f *fakeRepository) CreateUser(_ context.Context, user auth.User, passwordHash, salt string) (int64, error) {
	f.createdUser = user
	f.passwordHash = passwordHash
	f.salt = salt
	return 100100, nil
}

func (f *fakeRepository) UpdateUser(_ context.Context, userID int64, _, _ string, _ UserUpdate, passwordHash string) error {
	f.updatedUserID = userID
	f.updatedPassword = passwordHash
	return nil
}

func (f *fakeRepository) SetUserRoles(_ context.Context, userID int64, _, _ string, roleIDs []string) error {
	f.assignedUserID = userID
	f.assignedRoles = roleIDs
	return nil
}

func (f *fakeRepository) ListEntitlements(_ context.Context, sysType string) ([]auth.Menu, error) {
	f.listedSysType = sysType
	return f.menus, nil
}

func newSession(sysType, belongInfoID string, isAdmin int8) *auth.Session {
	return &auth.Session{
		User: auth.User{
			SysUserID:    100001,
			SysType:      sysType,
			BelongInfoID: belongInfoID,
			IsAdmin:      isAdmin,
		},
	}
}

func TestMerchantCreateUserUsesLegacyDefaultPasswordAndScope(t *testing.T) {
	repo := &fakeRepository{}
	service, err := NewService(repo, auth.SystemMerchant)
	if err != nil {
		t.Fatal(err)
	}
	sex := int8(2)
	_, err = service.CreateUser(context.Background(), newSession(auth.SystemMerchant, "MCH1001", 1), UserCreateRequest{
		LoginUsername: "operator",
		Realname:      "商户操作员",
		Telphone:      "13800000001",
		Sex:           &sex,
		UserNo:        "EMP1001",
		IsAdmin:       1,
		State:         1,
	})
	if err != nil {
		t.Fatal(err)
	}
	if repo.createdUser.SysType != auth.SystemMerchant || repo.createdUser.BelongInfoID != "MCH1001" {
		t.Fatalf("用户归属不正确：%+v", repo.createdUser)
	}
	if repo.createdUser.IsAdmin != 0 {
		t.Fatalf("商户新增用户必须按原版规则强制普通用户，实际为 %d", repo.createdUser.IsAdmin)
	}
	if repo.createdUser.AvatarURL != "https://jeequan.oss-cn-beijing.aliyuncs.com/jeepay/img/defava_f.png" {
		t.Fatalf("女用户默认头像不正确：%s", repo.createdUser.AvatarURL)
	}
	if err := bcrypt.CompareHashAndPassword([]byte(repo.passwordHash), []byte(defaultUserPassword)); err != nil {
		t.Fatalf("新用户默认密码不符合 Java 默认密码：%v", err)
	}
	if len(repo.salt) != 6 {
		t.Fatalf("认证 salt 应为 6 位，实际为 %q", repo.salt)
	}
}

func TestManagerCreateUserCanSetAdminFlag(t *testing.T) {
	repo := &fakeRepository{}
	service, err := NewService(repo, auth.SystemManager)
	if err != nil {
		t.Fatal(err)
	}
	sex := int8(1)
	_, err = service.CreateUser(context.Background(), newSession(auth.SystemManager, "0", 1), UserCreateRequest{
		LoginUsername: "manager",
		Realname:      "运营人员",
		Telphone:      "13800000002",
		Sex:           &sex,
		UserNo:        "EMP1002",
		IsAdmin:       1,
		State:         1,
	})
	if err != nil {
		t.Fatal(err)
	}
	if repo.createdUser.IsAdmin != 1 {
		t.Fatalf("运营平台 isAdmin 未按请求保存：%d", repo.createdUser.IsAdmin)
	}
}

func TestUpdateUserDecodesCustomPasswordLikeLegacyVue(t *testing.T) {
	repo := &fakeRepository{}
	service, err := NewService(repo, auth.SystemManager)
	if err != nil {
		t.Fatal(err)
	}
	reset, defaultPass := true, false
	err = service.UpdateUser(context.Background(), newSession(auth.SystemManager, "0", 1), 100002, UserUpdateRequest{
		ResetPass:   &reset,
		DefaultPass: &defaultPass,
		ConfirmPwd:  base64.StdEncoding.EncodeToString([]byte("NewPass123")),
	})
	if err != nil {
		t.Fatal(err)
	}
	if repo.updatedUserID != 100002 {
		t.Fatalf("更新用户 ID 不正确：%d", repo.updatedUserID)
	}
	if err := bcrypt.CompareHashAndPassword([]byte(repo.updatedPassword), []byte("NewPass123")); err != nil {
		t.Fatalf("修改密码未按 Vue Base64 字段解码：%v", err)
	}
}

func TestSetUserRolesRemovesDuplicates(t *testing.T) {
	repo := &fakeRepository{}
	service, err := NewService(repo, auth.SystemManager)
	if err != nil {
		t.Fatal(err)
	}
	if err := service.SetUserRoles(context.Background(), newSession(auth.SystemManager, "0", 1), 100002,
		[]string{"ROLE_A", "ROLE_A", "ROLE_B", " "}); err != nil {
		t.Fatal(err)
	}
	if repo.assignedUserID != 100002 || len(repo.assignedRoles) != 2 ||
		repo.assignedRoles[0] != "ROLE_A" || repo.assignedRoles[1] != "ROLE_B" {
		t.Fatalf("用户角色集合未去重：%+v", repo.assignedRoles)
	}
}

func TestShowEntitlementTreeBuildsLegacyMenuHierarchy(t *testing.T) {
	repo := &fakeRepository{menus: []auth.Menu{
		{EntID: "ENT_CHILD", PID: "ENT_ROOT", EntSort: 2, SysType: auth.SystemManager},
		{EntID: "ENT_ROOT", PID: "0", EntSort: 1, SysType: auth.SystemManager},
	}}
	service, err := NewService(repo, auth.SystemManager)
	if err != nil {
		t.Fatal(err)
	}
	tree, err := service.ShowEntitlementTree(context.Background(), newSession(auth.SystemManager, "0", 1), auth.SystemManager)
	if err != nil {
		t.Fatal(err)
	}
	if len(tree) != 1 || tree[0].EntID != "ENT_ROOT" ||
		len(tree[0].Children) != 1 || tree[0].Children[0].EntID != "ENT_CHILD" {
		t.Fatalf("菜单树结构不正确：%+v", tree)
	}
}

func TestMerchantCannotQueryManagerMenuTree(t *testing.T) {
	repo := &fakeRepository{}
	service, err := NewService(repo, auth.SystemMerchant)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.ShowEntitlementTree(context.Background(), newSession(auth.SystemMerchant, "MCH1001", 1), auth.SystemManager); err != nil {
		t.Fatal(err)
	}
	if repo.listedSysType != auth.SystemMerchant {
		t.Fatalf("商户后台应强制查询 MCH 菜单，实际查询 %s", repo.listedSysType)
	}
}
