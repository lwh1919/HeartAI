package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"regexp"
	"strings"

	"github.com/cloudwego/eino/components/tool"
	"github.com/cloudwego/eino/schema"
	"github.com/go-resty/resty/v2"
)

// API Constants
const (
	CourseAPI    = "https://lms.dgut.edu.cn/courseapi"
	AppsAPI      = "https://lms.dgut.edu.cn/apps"
	ClassroomAPI = "https://lms.dgut.edu.cn/apps"
)

// --- Login Tool ---

type LoginTool struct{}

func (t *LoginTool) Info(ctx context.Context) (*schema.ToolInfo, error) {
	return &schema.ToolInfo{
		Name: "login_and_get_tokens",
		Desc: "Logs in a student and a teacher to get their authentication tokens. Teacher credentials are read from environment variables if not provided.",
		ParamsOneOf: schema.NewParamsOneOfByParams(map[string]*schema.ParameterInfo{
			"student_username": {Type: "string", Desc: "Student's username", Required: true},
			"student_password": {Type: "string", Desc: "Student's password", Required: true},
			"teacher_username": {Type: "string", Desc: "Teacher's username", Required: false},
			"teacher_password": {Type: "string", Desc: "Teacher's password", Required: false},
		}),
	}, nil
}

func (t *LoginTool) InvokableRun(ctx context.Context, argumentsInJSON string, opts ...tool.Option) (string, error) {
	var args struct {
		StudentUsername string `json:"student_username"`
		StudentPassword string `json:"student_password"`
		TeacherUsername string `json:"teacher_username"`
		TeacherPassword string `json:"teacher_password"`
	}
	if err := json.Unmarshal([]byte(argumentsInJSON), &args); err != nil {
		return "", fmt.Errorf("failed to parse args: %v", err)
	}

	// Read teacher credentials from environment if not provided
	if args.TeacherUsername == "" {
		args.TeacherUsername = os.Getenv("UL_TEACHER_USERNAME")
		if args.TeacherUsername == "" {
			return "", fmt.Errorf("please set env UL_TEACHER_USERNAME")
		}
	}

	if args.TeacherPassword == "" {
		args.TeacherPassword = os.Getenv("UL_TEACHER_PASSWORD")
		if args.TeacherPassword == "" {
			return "", fmt.Errorf("please set UL_TEACHER_PASSWORD")
		}
	}

	if args.TeacherUsername == "" || args.TeacherPassword == "" {
		return "", fmt.Errorf("teacher credentials are missing and not set in UL_TEACHER_USERNAME/UL_TEACHER_PASSWORD env vars")
	}

	studentToken, studentID, err := userPassLogin(args.StudentUsername, args.StudentPassword)
	if err != nil {
		return "", fmt.Errorf("student login failed: %v", err)
	}

	teacherToken, _, err := userPassLogin(args.TeacherUsername, args.TeacherPassword)
	if err != nil {
		return "", fmt.Errorf("teacher login failed: %v", err)
	}

	return fmt.Sprintf(`{"student_token": "%s", "student_user_id": %d, "teacher_token": "%s"}`,
		studentToken, studentID, teacherToken), nil
}

// userPassLogin performs login and returns (authToken, userID, error)
func userPassLogin(username, password string) (string, int, error) {
	client := resty.New()
	client.SetRedirectPolicy(resty.NoRedirectPolicy())

	loginURL := CourseAPI + "/users/login/v2"

	resp, err := client.R().
		SetFormData(map[string]string{
			"loginName": username,
			"password":  password,
		}).
		Post(loginURL)

	// 关键修复：即使有错误，只要 resp 不是 nil，就继续处理
	// 因为 302 重定向可能会导致 error，但响应仍然有效
	if resp == nil {
		return "", 0, fmt.Errorf("no response received: %v", err)
	}

	// 调试：打印所有响应头

	// 调试：打印所有 cookies

	// 方法1：从 Cookies() 获取
	var authToken string
	var userInfoStr string

	for _, c := range resp.Cookies() {
		if c.Name == "AUTHORIZATION" {
			authToken = c.Value

		}
		if c.Name == "USERINFO" {
			userInfoStr = c.Value

		}
	}

	// 方法2：如果 Cookies() 没有，尝试解析 Set-Cookie 头
	if authToken == "" {
		setCookieHeaders := resp.Header()["Set-Cookie"]

		for _, setCookie := range setCookieHeaders {
			if token := extractAuthFromSetCookie(setCookie); token != "" {
				authToken = token

				break
			}
		}
	}

	if userInfoStr == "" {
		setCookieHeaders := resp.Header()["Set-Cookie"]
		for _, setCookie := range setCookieHeaders {
			if info := extractUserInfoFromSetCookie(setCookie); info != "" {
				userInfoStr = info

				break
			}
		}
	}

	if authToken == "" {
		return "", 0, fmt.Errorf("login failed, no AUTHORIZATION cookie")
	}

	// Decode USERINFO
	var userID int
	if userInfoStr != "" {
		decodedUserInfo, err := url.QueryUnescape(userInfoStr)
		if err != nil {

		} else {

			var ui struct {
				UserID int `json:"userId"`
			}
			if err := json.Unmarshal([]byte(decodedUserInfo), &ui); err != nil {

			} else {
				userID = ui.UserID
			}
		}
	}

	return authToken, userID, nil
}

// extractAuthFromSetCookie extracts AUTHORIZATION value from Set-Cookie header
func extractAuthFromSetCookie(setCookie string) string {
	// 处理 Python 代码中的特殊情况：re.sub(r';\s+,', r',', setCookie)
	setCookie = regexp.MustCompile(`;\s+,`).ReplaceAllString(setCookie, ",")

	// Set-Cookie 格式：AUTHORIZATION=token123; Path=/; HttpOnly
	if strings.HasPrefix(setCookie, "AUTHORIZATION=") {
		parts := strings.Split(setCookie, ";")
		if len(parts) > 0 {
			token := strings.TrimPrefix(parts[0], "AUTHORIZATION=")
			return strings.TrimSpace(token)
		}
	}
	return ""
}

// extractUserInfoFromSetCookie extracts USERINFO value from Set-Cookie header
func extractUserInfoFromSetCookie(setCookie string) string {
	setCookie = regexp.MustCompile(`;\s+,`).ReplaceAllString(setCookie, ",")

	if strings.HasPrefix(setCookie, "USERINFO=") {
		parts := strings.Split(setCookie, ";")
		if len(parts) > 0 {
			info := strings.TrimPrefix(parts[0], "USERINFO=")
			return strings.TrimSpace(info)
		}
	}
	return ""
}

// --- Check Activity Tool ---

type CheckActivityTool struct{}

func (t *CheckActivityTool) Info(ctx context.Context) (*schema.ToolInfo, error) {
	return &schema.ToolInfo{
		Name: "check_course_activities",
		Desc: "Lists courses and checks for unsigned attendance activities. Returns details including sign-in rate.",
		ParamsOneOf: schema.NewParamsOneOfByParams(map[string]*schema.ParameterInfo{
			"student_token":    {Type: "string", Desc: "Student Authorization Token", Required: true},
			"teacher_token":    {Type: "string", Desc: "Teacher Authorization Token (for checking rates)", Required: true},
			"target_course_id": {Type: "integer", Desc: "Specific course ID to check. If 0 or omitted, checks all courses.", Required: false},
		}),
	}, nil
}

func (t *CheckActivityTool) InvokableRun(ctx context.Context, argumentsInJSON string, opts ...tool.Option) (string, error) {
	var args struct {
		StudentToken   string `json:"student_token"`
		TeacherToken   string `json:"teacher_token"`
		TargetCourseID int    `json:"target_course_id"`
	}
	if err := json.Unmarshal([]byte(argumentsInJSON), &args); err != nil {
		return "", fmt.Errorf("failed to parse args: %v", err)
	}

	client := resty.New()

	// 1. Get Courses
	var coursesResp struct {
		CourseList []struct {
			ID      int    `json:"id"`
			Name    string `json:"name"`
			ClassID int    `json:"classId"`
		} `json:"courseList"`
	}

	resp, err := client.R().
		SetHeader("AUTHORIZATION", args.StudentToken).
		Get(CourseAPI + "/courses/students?publishStatus=1&pn=1&ps=50&type=1")
	if err != nil {
		return "", fmt.Errorf("failed to get courses: %v", err)
	}
	if err := json.Unmarshal(resp.Body(), &coursesResp); err != nil {
		return "", fmt.Errorf("failed to parse courses: %v", err)
	}

	var results []string

	// Helper to check a course
	checkCourse := func(courseID int, courseName string, classID int) {
		var actResp struct {
			OtherActivityDTOList []struct {
				RelationID   int    `json:"relationId"` // attendanceID
				RelationType int    `json:"relationType"`
				Title        string `json:"title"`
				PersonStatus int    `json:"personStatus"` // 0 = not signed in
				Status       int    `json:"status"`       // 1=processing?
			} `json:"otherActivityDTOList"`
		}

		resp, err := client.R().
			SetHeader("AUTHORIZATION", args.StudentToken).
			Get(fmt.Sprintf("%s/appHomeActivity/v4/%d", CourseAPI, courseID))
		if err != nil {
			results = append(results, fmt.Sprintf("Error checking course %s: %v", courseName, err))
			return
		}
		json.Unmarshal(resp.Body(), &actResp)

		for _, act := range actResp.OtherActivityDTOList {
			if act.RelationType == 1 && act.PersonStatus == 0 {
				// Found unsigned attendance
				var rateStr string = "Unknown"

				// Fetch detail from teacher API
				var detailResp struct {
					AbsenceNum    float64 `json:"absenceNum"`
					NotAbsenceNum float64 `json:"notAbsenceNum"`
				}

				tResp, err := client.R().
					SetHeader("AUTHORIZATION", args.TeacherToken).
					Get(fmt.Sprintf("%s/newAttendance/getNewAttendanceDetail/%d/1/1?pageSize=1000&keyword=", AppsAPI, act.RelationID))

				if err == nil {
					json.Unmarshal(tResp.Body(), &detailResp)
					total := detailResp.AbsenceNum + detailResp.NotAbsenceNum
					if total > 0 {
						rate := detailResp.AbsenceNum / total
						rateStr = fmt.Sprintf("%.2f%%", rate*100)
					}
				}

				results = append(results, fmt.Sprintf(
					"Unsigned Activity: [Course: %s (ID: %d, ClassID: %d)] [Activity: %s (ID: %d)] [Rate: %s]",
					courseName, courseID, classID, act.Title, act.RelationID, rateStr,
				))
			}
		}
	}

	if args.TargetCourseID != 0 {
		found := false
		for _, c := range coursesResp.CourseList {
			if c.ID == args.TargetCourseID {
				checkCourse(c.ID, c.Name, c.ClassID)
				found = true
				break
			}
		}
		if !found {
			return "Course not found", nil
		}
	} else {
		for _, c := range coursesResp.CourseList {
			checkCourse(c.ID, c.Name, c.ClassID)
		}
	}

	if len(results) == 0 {
		return "No unsigned activities found.", nil
	}

	return strings.Join(results, "\n"), nil
}

// --- Confirm Sign-in Tool ---

type ConfirmSignInTool struct{}

func (t *ConfirmSignInTool) Info(ctx context.Context) (*schema.ToolInfo, error) {
	return &schema.ToolInfo{
		Name: "confirm_signin",
		Desc: "Performs sign-in for a student using the teacher's token.",
		ParamsOneOf: schema.NewParamsOneOfByParams(map[string]*schema.ParameterInfo{
			"teacher_token":   {Type: "string", Desc: "Teacher Authorization Token", Required: true},
			"attendance_id":   {Type: "integer", Desc: "Attendance ID (Relation ID)", Required: true},
			"student_user_id": {Type: "integer", Desc: "Student User ID to sign in", Required: true},
		}),
	}, nil
}

func (t *ConfirmSignInTool) InvokableRun(ctx context.Context, argumentsInJSON string, opts ...tool.Option) (string, error) {
	var args struct {
		TeacherToken  string `json:"teacher_token"`
		AttendanceID  int    `json:"attendance_id"`
		StudentUserID int    `json:"student_user_id"`
	}
	if err := json.Unmarshal([]byte(argumentsInJSON), &args); err != nil {
		return "", fmt.Errorf("failed to parse args: %v", err)
	}

	client := resty.New()

	payload := map[string]interface{}{
		"attendanceID": args.AttendanceID,
		"users": []map[string]interface{}{
			{
				"userID": args.StudentUserID,
				"status": 2, // 2 = Teacher signed
			},
		},
	}

	resp, err := client.R().
		SetHeader("AUTHORIZATION", args.TeacherToken).
		SetBody(payload).
		Post(AppsAPI + "/newAttendance/signByTea")

	if err != nil {
		return "", fmt.Errorf("sign-in request failed: %v", err)
	}

	return fmt.Sprintf("Sign-in response: %s", resp.String()), nil
}
