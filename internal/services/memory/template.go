package memory

import "strings"

// ReplaceVariables 替换模板中的变量
// 变量格式：${variable_name}
// 示例：ReplaceVariables("Hello ${name}", map[string]string{"name": "World"}) => "Hello World"
func ReplaceVariables(template string, vars map[string]string) string {
	result := template

	for key, value := range vars {
		placeholder := "${" + key + "}"
		result = strings.ReplaceAll(result, placeholder, value)
	}

	return result
}
