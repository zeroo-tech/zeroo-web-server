// Package accesstoken 对外接入密钥（切片 G）。
// 供外部集成方携带（如推/拉流 URL 的 ?token=）；列表只回显掩码，完整串仅新建/重置时返回一次。
package accesstoken

// AccessToken 接入密钥实体。
type AccessToken struct {
	ID         int64  `json:"id"`
	Name       string `json:"name"`
	Token      string `json:"token"`
	Enabled    bool   `json:"enabled"`
	Remark     string `json:"remark"`
	CreateTime string `json:"createTime"`
	UpdateTime string `json:"updateTime"`
}

// Repository 接入密钥仓储。
type Repository interface {
	List(page, count int) ([]*AccessToken, int64, error)
	GetByID(id int64) (*AccessToken, error)
	GetByToken(token string) (*AccessToken, error)
	Create(t *AccessToken) error
	Update(t *AccessToken) error
	Delete(id int64) error
}
