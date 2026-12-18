package validator

type ArticleGroup struct {
	Pid    int `json:"pid" rule:"number"`
	Sort   int `json:"sort" rule:"number,min:0"`
	Status int `json:"status" rule:"number,min:0,max:1"`
	Scope  int `json:"scope" rule:"number,min:1,max:2"`
}

var ArticleGroupMessage = map[string]string{
	"pid.number":    "pid 只能是数字！",
	"sort.number":   "排序只能是数字！",
	"sort.min":      "排序不能小于 0！",
	"status.number": "状态只能是数字！",
	"status.min":    "状态只能是 0 或 1！",
	"status.max":    "状态只能是 0 或 1！",
	"scope.number":  "可见范围只能是数字！",
	"scope.min":     "可见范围只能是 1 或 2！",
	"scope.max":     "可见范围只能是 1 或 2！",
}

func (this ArticleGroup) Message() map[string]string {
	return ArticleGroupMessage
}

func (this ArticleGroup) Struct() any {
	return this
}
