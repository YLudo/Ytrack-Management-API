package main

import (
	"Ytrack-Manager/ApiInterface"
	"Ytrack-Manager/tools"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"
)

var client *ApiInterface.Client

type Campus struct {
	Id       int                    `json:"id"`
	Name     string                 `json:"name"`
	Type     string                 `json:"type"`
	Attrs    map[string]interface{} `json:"attrs"`
	Children map[string]CampusChild `json:"children"`
}

type CampusChild struct {
	Id    int    `json:"id"`
	Name  string `json:"name"`
	Index int    `json:"index"`
}

type Progress struct {
	Id      int     `json:"id"`
	Path    string  `json:"path"`
	Grade   float64 `json:"grade"`
	IsDone  bool    `json:"isDone"`
	EventId int     `json:"eventId"`
	Object  struct {
		Name string `json:"name"`
		Type string `json:"type"`
	} `json:"object"`
}

type QuestProgress struct {
	Id                 int     `json:"id"`
	Name               string  `json:"name"`
	Completion         float64 `json:"completion"`
	CompletedExercises int     `json:"completedExercises"`
	TotalExercises     int     `json:"totalExercises"`
}

type CourseProgress struct {
	Id         int             `json:"id"`
	Name       string          `json:"name"`
	Completion float64         `json:"completion"`
	Quests     []QuestProgress `json:"quests"`
}

func GetCampus(campusName string) (Campus, error) {
	var campus Campus

	resp, err := http.Get("https://ytrack.learn.ynov.com/api/object/" + campusName)
	if err != nil {
		return Campus{}, err
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return Campus{}, err
	}
	temp := make(map[string]interface{})

	err = json.Unmarshal(body, &temp)
	if err != nil {
		return Campus{}, err
	}

	defer func() {
		if r := recover(); r != nil {
			log.Fatal("The campus name was not found, check the platform configuration file")
		}
	}()

	campus.Id = int(temp["id"].(float64))
	campus.Name = temp["name"].(string)
	campus.Type = temp["type"].(string)
	campus.Attrs = temp["attrs"].(map[string]interface{})
	campus.Children = make(map[string]CampusChild)

	if children, ok := temp["children"].(map[string]interface{}); ok {
		for key := range children {
			child := children[key].(map[string]interface{})
			campus.Children[key] = CampusChild{
				Id:    int(child["id"].(float64)),
				Name:  key,
				Index: int(child["index"].(float64)),
			}
		}
	}

	return campus, nil
}

type Course struct {
	Id     int    `json:"id"`
	Name   string `json:"name"`
	Campus string `json:"campus"`
}

func loadQueryFromFile(filename string) (string, error) {
	content, err := os.ReadFile(filename)
	if err != nil {
		return "", err
	}
	return string(content), nil
}

func GetCampusCourses(campusName string, client *ApiInterface.Client) ([]Course, error) {
	query, err := loadQueryFromFile("queries/queryCampusEvents.graphql")
	if err != nil {
		return nil, err
	}
	data, err := client.Run(query, map[string]interface{}{"campusName": campusName})
	if err != nil {
		return nil, err
	}
	var courses []Course
	for _, v := range data["event"].([]interface{}) {
		course := v.(map[string]interface{})
		courses = append(courses, Course{
			Id:     int(course["id"].(float64)),
			Name:   course["object"].(map[string]interface{})["name"].(string),
			Campus: course["object"].(map[string]interface{})["campus"].(string),
		})
	}

	return courses, nil
}

func GetUserCourses(campusName string, userId int, client *ApiInterface.Client) ([]Course, error) {
	query, err := loadQueryFromFile("queries/queryUserEvents.graphql")
	if err != nil {
		return nil, err
	}
	data, err := client.Run(query, map[string]interface{}{"campusName": campusName, "userID": userId})
	if err != nil {
		return nil, err
	}
	var courses []Course
	for _, v := range data["user"].([]interface{})[0].(map[string]interface{})["events"].([]interface{}) {
		course := v.(map[string]interface{})["event"].(map[string]interface{})
		courses = append(courses, Course{
			Id:     int(course["id"].(float64)),
			Name:   course["object"].(map[string]interface{})["name"].(string),
			Campus: course["object"].(map[string]interface{})["campus"].(string),
		})
	}

	return courses, nil
}

func GetUserNames(userId int, client *ApiInterface.Client) (string, string, error) {
	query, err := loadQueryFromFile("queries/get_user_name.graphql")
	if err != nil {
		return "", "", err
	}
	data, err := client.Run(query, map[string]interface{}{"userID": userId})
	if err != nil {
		return "", "", err
	}
	return data["user"].([]interface{})[0].(map[string]interface{})["firstName"].(string), data["user"].([]interface{})[0].(map[string]interface{})["lastName"].(string), nil
}

func RegisterUserToCourse(userId int, courseId int, client *ApiInterface.Client) error {
	query, err := loadQueryFromFile("queries/insert_event_user.graphql")
	if err != nil {
		return err
	}
	_, err = client.Run(query, map[string]interface{}{"objects": []map[string]interface{}{{"eventId": courseId, "userId": userId}}})
	if err != nil {
		return err
	}
	return nil
}

func RemoveUserFromCourse(userId int, courseId int, client *ApiInterface.Client) error {
	query, err := loadQueryFromFile("queries/remove_user_from_event.graphql")
	if err != nil {
		return err
	}
	_, err = client.Run(query, map[string]interface{}{"userId": userId, "eventId": courseId})
	if err != nil {
		return err
	}
	return nil
}

func GetUserProgressForEvents(userId int, eventIds []int, client *ApiInterface.Client) ([]Progress, error) {
	query, err := loadQueryFromFile("queries/get_user_progress.graphql")
	if err != nil {
		return nil, err
	}

	variables := map[string]interface{}{
		"userId": userId,
	}

	if len(eventIds) > 0 {
		variables["eventIds"] = eventIds
	}

	data, err := client.Run(query, variables)
	if err != nil {
		return nil, err
	}

	var progresses []Progress
	progressData, ok := data["progress"].([]interface{})
	if !ok {
		return []Progress{}, nil
	}

	for _, v := range progressData {
		p := v.(map[string]interface{})
		obj := p["object"].(map[string]interface{})

		progresses = append(progresses, Progress{
			Id:      int(p["id"].(float64)),
			Path:    p["path"].(string),
			Grade:   p["grade"].(float64),
			IsDone:  p["isDone"].(bool),
			EventId: int(p["eventId"].(float64)),
			Object: struct {
				Name string `json:"name"`
				Type string `json:"type"`
			}{
				Name: obj["name"].(string),
				Type: obj["type"].(string),
			},
		})
	}

	return progresses, nil
}

func parsePath(path string) (courseName, questName string, err error) {
	parts := strings.Split(strings.Trim(path, "/"), "/")
	if len(parts) < 3 {
		return "", "", fmt.Errorf("invalid progress path format: %s", path)
	}
	return parts[1], parts[2], nil
}

func GetUserCoursesWithProgress(userId int, client *ApiInterface.Client, campusData map[string]interface{}) ([]CourseProgress, error) {
	userCourses, err := GetUserCourses("yskills", userId, client)
	if err != nil {
		return nil, fmt.Errorf("could not get user courses: %w", err)
	}
	if len(userCourses) == 0 {
		return []CourseProgress{}, nil
	}

	var courseEventIds []int
	for _, course := range userCourses {
		courseEventIds = append(courseEventIds, course.Id)
	}

	allProgressRecords, err := GetUserProgressForEvents(userId, courseEventIds, client)
	if err != nil {
		return nil, fmt.Errorf("could not get user progress for events: %w", err)
	}

	progressCounts := make(map[string]map[string]int)
	for _, progress := range allProgressRecords {
		if !progress.IsDone {
			continue
		}

		courseName, questName, err := parsePath(progress.Path)
		if err != nil {
			log.Printf("Skipping progress record with invalid path '%s': %v", progress.Path, err)
			continue
		}

		if _, ok := progressCounts[courseName]; !ok {
			progressCounts[courseName] = make(map[string]int)
		}
		progressCounts[courseName][questName]++
	}

	var coursesProgress []CourseProgress
	allCampusCourses := campusData["children"].(map[string]interface{})

	for _, userCourse := range userCourses {
		courseData, ok := allCampusCourses[userCourse.Name].(map[string]interface{})
		if !ok {
			log.Printf("Course '%s' not found in campus data, skipping.", userCourse.Name)
			continue
		}

		courseProgress := CourseProgress{
			Id:     userCourse.Id,
			Name:   userCourse.Name,
			Quests: []QuestProgress{},
		}

		var totalCourseExercises, completedCourseExercises int
		quests, ok := courseData["children"].(map[string]interface{})
		if !ok {
			log.Printf("No children (quests) found for course '%s', skipping.", userCourse.Name)
			continue
		}

		for questKey, questInterface := range quests {
			quest := questInterface.(map[string]interface{})
			if quest["type"].(string) != "quest" {
				continue
			}

			questChildren, ok := quest["children"].(map[string]interface{})
			if !ok {
				questChildren = make(map[string]interface{})
			}

			totalQuestExercises := len(questChildren)
			if totalQuestExercises == 0 {
				continue
			}

			completedCount := 0
			if courseQuests, ok := progressCounts[userCourse.Name]; ok {
				if count, ok := courseQuests[questKey]; ok {
					completedCount = count
				}
			}

			questProgress := QuestProgress{
				Id:                 int(quest["id"].(float64)),
				Name:               quest["name"].(string),
				TotalExercises:     totalQuestExercises,
				CompletedExercises: completedCount,
				Completion:         (float64(completedCount) / float64(totalQuestExercises)) * 100,
			}
			courseProgress.Quests = append(courseProgress.Quests, questProgress)

			totalCourseExercises += totalQuestExercises
			completedCourseExercises += completedCount
		}

		if totalCourseExercises > 0 {
			courseProgress.Completion = (float64(completedCourseExercises) / float64(totalCourseExercises)) * 100
		}

		coursesProgress = append(coursesProgress, courseProgress)
	}

	return coursesProgress, nil
}

func ExtractId(token string) (int, error) {
	payload, err := ApiInterface.Decode(token)
	if err != nil {
		return 0, err
	}
	id, err := strconv.Atoi(payload["https://hasura.io/jwt/claims"].(map[string]interface{})["x-hasura-user-id"].(string))
	return id, nil
}

func ExtractRoles(token string) ([]string, error) {
	payload, err := ApiInterface.Decode(token)
	if err != nil {
		return nil, err
	}
	roles := payload["https://hasura.io/jwt/claims"].(map[string]interface{})["x-hasura-allowed-roles"].([]interface{})
	var rolesString []string
	for _, role := range roles {
		rolesString = append(rolesString, role.(string))
	}
	return rolesString, nil
}

func returnJsonError(w http.ResponseWriter, err error, status int) {
	log.Println(err)
	w.Header().Set("Content-Type", "application/json")
	jsonData, err := json.Marshal(struct {
		Error string `json:"error"`
	}{
		Error: err.Error(),
	})
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	http.Error(w, string(jsonData), status)
}

func returnJson(w http.ResponseWriter, data interface{}) {
	w.Header().Set("Content-Type", "application/json")
	jsonData, err := json.Marshal(data)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
	}
	_, err = w.Write(jsonData)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
	}
}

func main() {

	var errr error
	var platformConfig tools.Config

	platformConfig, errr = tools.LoadConfigFromFile("config.json")

	client, errr = ApiInterface.NewClient(platformConfig.Domain)
	if errr != nil {
		log.Fatal(errr)
	}

	http.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		returnJson(w, "Welcome to the Ytrack Manager API")
	})

	http.HandleFunc("/swagger/", func(w http.ResponseWriter, r *http.Request) {
		http.ServeFile(w, r, "swagger/"+r.URL.Path[8:])
	})

	http.HandleFunc("/campus", func(w http.ResponseWriter, r *http.Request) {
		campus, err := GetCampus(platformConfig.CampusName)
		if err != nil {
			returnJsonError(w, err, http.StatusInternalServerError)
			return
		}
		returnJson(w, struct {
			Id   int    `json:"id"`
			Name string `json:"name"`
			Type string `json:"type"`
		}{
			Id:   campus.Id,
			Name: campus.Name,
			Type: campus.Type,
		})
	})

	http.HandleFunc("/user", func(w http.ResponseWriter, r *http.Request) {
		returnJson(w, "not implemented yet")
	})

	http.HandleFunc("/user/name", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Headers", "x-token")
		if r.Method == "OPTIONS" {
			w.WriteHeader(http.StatusOK)
			return
		}

		token := r.Header.Get("x-token")
		if token == "" {
			returnJsonError(w, errors.New("x-token header is missing"), http.StatusBadRequest)
			return
		}

		id, err := ExtractId(token)
		if err != nil {
			returnJsonError(w, err, http.StatusBadRequest)
			return
		}

		firstName, lastName, err := GetUserNames(id, client)
		if err != nil {
			returnJsonError(w, err, http.StatusInternalServerError)
			return
		}
		returnJson(w, struct {
			FirstName string `json:"firstName"`
			LastName  string `json:"lastName"`
		}{
			FirstName: firstName,
			LastName:  lastName,
		})
	})

	http.HandleFunc("/user/roles", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Headers", "x-token")
		if r.Method == "OPTIONS" {
			w.WriteHeader(http.StatusOK)
			return
		}

		token := r.Header.Get("x-token")
		if token == "" {
			returnJsonError(w, errors.New("x-token header is missing"), http.StatusBadRequest)
			return
		}

		roles, err := ExtractRoles(token)
		if err != nil {
			returnJsonError(w, err, http.StatusBadRequest)
			return
		}
		returnJson(w, struct {
			Roles []string `json:"roles"`
		}{
			Roles: roles,
		})
	})

	http.HandleFunc("/user/extractId", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Headers", "x-token")
		if r.Method == "OPTIONS" {
			w.WriteHeader(http.StatusOK)
			return
		}

		token := r.Header.Get("x-token")
		if token == "" {
			returnJsonError(w, errors.New("x-token header is missing"), http.StatusBadRequest)
			return
		}

		id, err := ExtractId(token)
		if err != nil {
			returnJsonError(w, err, http.StatusBadRequest)
			return
		}
		returnJson(w, struct {
			Id int `json:"id"`
		}{
			Id: id,
		})
	})

	http.HandleFunc("/user/courses", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Headers", "x-token")
		if r.Method == "OPTIONS" {
			w.WriteHeader(http.StatusOK)
			return
		}

		token := r.Header.Get("x-token")
		if token == "" {
			returnJsonError(w, errors.New("x-token header is missing"), http.StatusBadRequest)
			return
		}
		userId, err := ExtractId(token)
		if err != nil {
			returnJsonError(w, err, http.StatusBadRequest)
			return
		}

		resp, err := http.Get("https://ytrack.learn.ynov.com/api/object/yskills")
		if err != nil {
			returnJsonError(w, fmt.Errorf("failed to fetch campus data: %w", err), http.StatusInternalServerError)
			return
		}
		defer resp.Body.Close()

		body, err := io.ReadAll(resp.Body)
		if err != nil {
			returnJsonError(w, fmt.Errorf("failed to read campus response body: %w", err), http.StatusInternalServerError)
			return
		}

		var campusData map[string]interface{}
		if err := json.Unmarshal(body, &campusData); err != nil {
			returnJsonError(w, fmt.Errorf("failed to unmarshal campus data: %w", err), http.StatusInternalServerError)
			return
		}

		progressData, err := GetUserCoursesWithProgress(userId, client, campusData)
		if err != nil {
			returnJsonError(w, fmt.Errorf("failed to get courses with progress: %w", err), http.StatusInternalServerError)
			return
		}

		returnJson(w, progressData)
	})

	http.HandleFunc("/user/availableCourses", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Headers", "x-token")
		if r.Method == "OPTIONS" {
			w.WriteHeader(http.StatusOK)
			return
		}

		time.Sleep(500 * time.Millisecond)

		token := r.Header.Get("x-token")
		if token == "" {
			returnJsonError(w, errors.New("x-token header is missing"), http.StatusBadRequest)
			return
		}

		id, err := ExtractId(token)
		if err != nil {
			returnJsonError(w, err, http.StatusBadRequest)
			return
		}
		
		courses, err := GetCampusCourses(platformConfig.CampusName, client)
		if err != nil {
			returnJsonError(w, err, http.StatusInternalServerError)
			return
		}
		
		userCourses, err := GetUserCourses(platformConfig.CampusName, id, client)
		if err != nil {
			returnJsonError(w, err, http.StatusInternalServerError)
			return
		}
		
		var availableCourses []Course
		for _, course := range courses {
			found := false
			for _, userCourse := range userCourses {
				if course.Id == userCourse.Id {
					found = true
					break
				}
			}
			if !found {
				availableCourses = append(availableCourses, course)
			}
		}
		returnJson(w, availableCourses)
	})

	http.HandleFunc("/campus/courses", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		if r.Method == "OPTIONS" {
			w.WriteHeader(http.StatusOK)
			return
		}
		campus, err := GetCampusCourses(platformConfig.CampusName, client)
		if err != nil {
			returnJsonError(w, err, http.StatusInternalServerError)
			return
		}
		returnJson(w, campus)
	})

	http.HandleFunc("/campus/courses/register", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Methods", "POST, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type, x-token")
		if r.Method == "OPTIONS" {
			w.WriteHeader(http.StatusOK)
			return
		}
		
		token := r.Header.Get("x-token")
		if token == "" {
			returnJsonError(w, errors.New("x-token header is missing"), http.StatusBadRequest)
			return
		}
		
		userId, err := ExtractId(token)
		if err != nil {
			returnJsonError(w, err, http.StatusBadRequest)
			return
		}
		
		var body struct {
			CourseId int `json:"courseId"`
		}
		err = json.NewDecoder(r.Body).Decode(&body)
		if err != nil {
			returnJsonError(w, err, http.StatusBadRequest)
			return
		}
		err = RegisterUserToCourse(userId, body.CourseId, client)
		if err != nil {
			returnJsonError(w, err, http.StatusInternalServerError)
			return
		}
		returnJson(w, struct {
			Message string `json:"message"`
		}{
			Message: "User registered to the course",
		})
	})

	http.HandleFunc("/campus/courses/unregister", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Methods", "POST, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type, x-token")
		if r.Method == "OPTIONS" {
			w.WriteHeader(http.StatusOK)
			return
		}
		
		token := r.Header.Get("x-token")
		if token == "" {
			returnJsonError(w, errors.New("x-token header is missing"), http.StatusBadRequest)
			return
		}
		
		userId, err := ExtractId(token)
		if err != nil {
			returnJsonError(w, err, http.StatusBadRequest)
			return
		}
		
		var body struct {
			CourseId int `json:"courseId"`
		}
		err = json.NewDecoder(r.Body).Decode(&body)
		if err != nil {
			returnJsonError(w, err, http.StatusBadRequest)
			return
		}
		
		err = RemoveUserFromCourse(userId, body.CourseId, client)
		if err != nil {
			returnJsonError(w, err, http.StatusInternalServerError)
			return
		}
		returnJson(w, struct {
			Message string `json:"message"`
		}{
			Message: "User unregistered from the course",
		})
	})

	if platformConfig.LocalStart == true {
		fmt.Println("Server started on port 8080")
		log.Fatalln(http.ListenAndServe(":8080", nil))
	} else {
		port := os.Getenv("PORT")
		fmt.Println("Server started on port " + port)
		addr := net.JoinHostPort("::", port)
		server := &http.Server{Addr: addr}
		log.Fatalln(server.ListenAndServe())
	}
}