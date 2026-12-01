package service

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"

	"example.com/base/internal/auth/model"
	tokenauth "example.com/base/internal/common/auth"
	appContext "example.com/base/internal/common/context"
	"example.com/base/pkg/errs"
	basemodel "example.com/base/pkg/model"
	"example.com/base/pkg/types"
)

// Repository 由账户业务消费方定义。
type Repository interface {
	Create(context.Context, *model.User) error
	GetByUsername(context.Context, string) (*model.User, error)
	Get(context.Context, types.BigInt) (*model.User, error)
	Page(context.Context, *model.Query) ([]model.User, int64, error)
}

// Service 负责密码哈希、身份校验及令牌签发。
type Service struct {
	repo      Repository
	tokens    tokenauth.TokenManager
	dummyHash []byte
}

// NewService 创建固定成本的无效账户密码比较，减少用户名枚举时序差异。
func NewService(repo Repository, tokens tokenauth.TokenManager) (*Service, error) {
	dummy, err := bcrypt.GenerateFromPassword([]byte("invalid-login-placeholder"), bcrypt.DefaultCost)
	if err != nil {
		return nil, err
	}
	return &Service{repo: repo, tokens: tokens, dummyHash: dummy}, nil
}
func public(u *model.User) model.UserVO {
	return model.UserVO{ID: u.ID, Username: u.Username, Nickname: u.Nickname}
}

// Register 创建普通聊天账户，不授予系统管理权限。
func (s *Service) Register(ctx context.Context, f *model.RegisterForm) (*model.UserVO, error) {
	name := strings.ToLower(f.Username)
	nickname := strings.TrimSpace(f.Nickname)
	if nickname == "" || len([]byte(f.Password)) < 8 || len([]byte(f.Password)) > 72 {
		return nil, errs.BadRequest("昵称不能为空，密码须为 8 至 72 字节")
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(f.Password), bcrypt.DefaultCost)
	if err != nil {
		return nil, fmt.Errorf("生成密码哈希: %w", err)
	}
	u := &model.User{Username: name, Nickname: nickname, PasswordHash: string(hash), Enabled: true}
	if err := s.repo.Create(ctx, u); err != nil {
		if errors.Is(err, gorm.ErrDuplicatedKey) {
			return nil, &errs.AppError{Code: "A0409", Msg: "用户名已存在", HTTPStatus: 409}
		}
		return nil, err
	}
	out := public(u)
	return &out, nil
}

// Login 使用统一失败消息，密码与权限不写入日志。
func (s *Service) Login(ctx context.Context, f *model.LoginForm) (*model.LoginVO, error) {
	u, err := s.repo.GetByUsername(ctx, strings.ToLower(f.Username))
	if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, err
	}
	hash := s.dummyHash
	if err == nil {
		hash = []byte(u.PasswordHash)
	}
	passwordErr := bcrypt.CompareHashAndPassword(hash, []byte(f.Password))
	if err != nil || passwordErr != nil || !u.Enabled {
		return nil, errs.Unauthorized("用户名或密码错误")
	}
	raw, err := s.tokens.Issue(ctx, appContext.User{ID: u.ID, Permissions: []string{}})
	if err != nil {
		return nil, err
	}
	return &model.LoginVO{AccessToken: raw, TokenType: "Bearer", User: public(u)}, nil
}

// Get 拒绝已删除或禁用账户。
func (s *Service) Get(ctx context.Context, id types.BigInt) (*model.UserVO, error) {
	u, err := s.repo.Get(ctx, id)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, errs.Unauthorized("账户已失效")
	}
	if err != nil {
		return nil, err
	}
	if !u.Enabled {
		return nil, errs.Unauthorized("账户已禁用")
	}
	out := public(u)
	return &out, nil
}

// Page 返回登录用户可见的通讯录。
func (s *Service) Page(ctx context.Context, q *model.Query) (*basemodel.PagedData[model.UserVO], error) {
	list, total, err := s.repo.Page(ctx, q)
	if err != nil {
		return nil, err
	}
	out := make([]model.UserVO, 0, len(list))
	for i := range list {
		out = append(out, public(&list[i]))
	}
	return &basemodel.PagedData[model.UserVO]{List: out, Total: total, PageNum: q.PageNum, PageSize: q.PageSize}, nil
}

// Validate 同时校验令牌和账户状态，供长连接定期重新认证。
func (s *Service) Validate(ctx context.Context, raw string) (types.BigInt, error) {
	u, err := s.tokens.Parse(ctx, raw)
	if err != nil {
		return 0, err
	}
	if _, err := s.Get(ctx, u.ID); err != nil {
		return 0, err
	}
	return u.ID, nil
}
