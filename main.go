package main

import (
	"context"
	"database/sql"
	"encoding/xml"
	"errors"
	"fmt"
	"html"
	"io"
	"net/http"
	"os"
	"strconv"
	"time"

	"github.com/azs06/gator/internal/config"
	"github.com/azs06/gator/internal/database"
	"github.com/google/uuid"
	_ "github.com/lib/pq"
)

type State struct {
	config *config.Config
	db     *database.Queries
}
type Command struct {
	name string
	args []string
}

type Commands struct {
	handlers map[string]func(*State, Command) error
}

type RSSFeed struct {
	Channel struct {
		Title       string    `xml:"title"`
		Link        string    `xml:"link"`
		Description string    `xml:"description"`
		Item        []RSSItem `xml:"item"`
	} `xml:"channel"`
}

type RSSItem struct {
	Title       string `xml:"title"`
	Link        string `xml:"link"`
	Description string `xml:"description"`
	PubDate     string `xml:"pubDate"`
}

func (item RSSItem) Unescape() RSSItem {
	item.Description = html.UnescapeString(item.Description)
	item.Link = html.UnescapeString(item.Link)
	item.PubDate = html.UnescapeString(item.PubDate)
	item.Title = html.UnescapeString(item.Title)
	return item
}

func (c *Commands) run(s *State, cmd Command) error {
	cmdName := cmd.name
	if cmdName == "" {
		return nil
	}
	if c.handlers[cmdName] == nil {
		return errors.New("command does not exist")
	}
	return c.handlers[cmdName](s, cmd)
}

func (c *Commands) register(name string, f func(*State, Command) error) {
	if name == "" {
		return
	} else {
		c.handlers[name] = f
	}
}

func middlewareLoggedIn(hanlder func(s *State, cmd Command, user database.User) error) func(*State, Command) error {
	return func(s *State, c Command) error {
		ctx := context.Background()
		user, err := s.db.GetUser(ctx, s.config.CurrentUserName)
		if err != nil {
			return fmt.Errorf("user not logged in: %w", err)
		}
		return hanlder(s, c, user)
	}
}

func handlerLogin(s *State, cmd Command) error {
	if len(cmd.args) == 0 {
		return errors.New("username is required")
	}
	username := cmd.args[0]
	i, err := getUser(s, cmd)
	if err != nil {
		os.Exit(1)
	}
	if err := s.config.SetUser(i.Name); err != nil {
		return err
	}
	fmt.Printf("User %s has been set\n", username)
	return nil
}

func getUser(s *State, cmd Command) (database.User, error) {
	if len(cmd.args) == 0 {
		return database.User{}, errors.New("username is required")
	}
	username := cmd.args[0]
	ctx := context.Background()
	return s.db.GetUser(ctx, username)
}

func handleReset(s *State, _ Command) error {
	ctx := context.Background()
	err := s.db.DeleteUsers(ctx)
	return err
}

func handleRegister(s *State, cmd Command) error {
	if len(cmd.args) == 0 {
		return errors.New("username is required")
	}
	username := cmd.args[0]
	i, err := getUser(s, cmd)
	if i.Name != "" {
		os.Exit(1)
	}

	id := uuid.New()
	created_at := time.Now()
	updated_at := time.Now()
	ctx := context.Background()
	user := database.CreateUserParams{
		ID: id,
		CreatedAt: sql.NullTime{
			Time:  created_at,
			Valid: true,
		},
		UpdatedAt: sql.NullTime{
			Time:  updated_at,
			Valid: true,
		},
		Name: username,
	}
	i, err = s.db.CreateUser(ctx, user)
	if err != nil {
		fmt.Println(err)
		return err
	}
	s.config.SetUser(i.Name)
	fmt.Println("A user was created")
	fmt.Println(i)
	return nil
}

func isUserLoggedIn(s *State, username string) bool {
	return s.config.CurrentUserName == username
}

func getAllUsers(s *State, _ Command) error {
	ctx := context.Background()
	users, err := s.db.GetUsers(ctx)
	if err != nil {
		return err
	}

	for _, v := range users {
		userString := v.Name
		isLoggedIn := isUserLoggedIn(s, v.Name)
		if isLoggedIn == true {
			userString += " (current)"
		}
		fmt.Println(userString)
	}

	return nil
}

func fetchFeed(ctx context.Context, feedURL string) (*RSSFeed, error) {
	var feed RSSFeed
	var feedItem []RSSItem
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, feedURL, nil)
	if err != nil {
		fmt.Printf("Error creating request: %v\n", err)
		return &feed, err
	}
	req.Header.Set("User-Agent", "gator")
	client := &http.Client{}
	resp, err := client.Do(req)
	if err != nil {
		fmt.Printf("Error sending request: %v\n", err)
		return &feed, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		fmt.Printf("Error reading response body: %v\n", err)
		return &feed, err
	}

	err = xml.Unmarshal(body, &feed)

	if err != nil {
		return &feed, err
	}
	feed.Channel.Description = html.UnescapeString(feed.Channel.Description)
	feed.Channel.Title = html.UnescapeString(feed.Channel.Title)
	for _, v := range feed.Channel.Item {
		feedItem = append(feedItem, v.Unescape())
	}
	feed.Channel.Item = feedItem
	feed.Channel.Link = html.UnescapeString(feed.Channel.Link)
	return &feed, nil
}

func handleGetFeed(s *State, _ Command) error {
	ctx := context.Background()
	url := "https://www.wagslane.dev/index.xml"

	feed, err := fetchFeed(ctx, url)
	if err != nil {
		return err
	}
	fmt.Println("Title:", feed.Channel.Title)
	fmt.Println("Description:", feed.Channel.Description)
	fmt.Println("Items:")
	for i, item := range feed.Channel.Item {
		fmt.Printf("  %d. %s - %s\n", i+1, item.Title, item.Link)
	}
	return nil
}

func addFeed(s *State, c Command, currentUser database.User) error {
	ctx := context.Background()
	id := uuid.New()
	if len(c.args) < 2 || len(c.args) == 0 {
		return errors.New("Not enough arguments provided to add feed")
	}
	name := c.args[0]
	url := c.args[1]
	created_at := time.Now()
	updated_at := time.Now()
	feed := database.CreateFeedParams{
		ID: id,
		CreatedAt: sql.NullTime{
			Time:  created_at,
			Valid: true,
		},
		UpdatedAt: sql.NullTime{
			Time:  updated_at,
			Valid: true,
		},
		Name:   name,
		Url:    url,
		UserID: currentUser.ID,
	}

	_, err := s.db.CreateFeed(ctx, feed)
	if err != nil {
		return err
	}
	fmt.Println("A feed was added!")
	followCmd := Command{name: "follow", args: []string{url}}
	follow(s, followCmd, currentUser)
	return nil

}

func getUserById(s *State, _ Command, userId uuid.UUID) (database.User, error) {
	ctx := context.Background()
	user, err := s.db.GetUserById(ctx, userId)
	if err != nil {
		return database.User{}, err
	}

	return user, nil
}

func getAllFeeds(s *State, c Command) error {
	ctx := context.Background()
	feeds, err := s.db.GetFeeds(ctx)
	if err != nil {
		return err
	}
	for _, v := range feeds {
		feedUser, err := getUserById(s, c, v.UserID)
		username := ""
		if err == nil {
			username = feedUser.Name
		}
		fmt.Println(v.Name + " " + v.Url + " " + username)
	}
	return nil
}

func follow(s *State, c Command, user database.User) error {
	args := c.args
	if len(args) == 0 {
		return errors.New("No argument provided")
	}
	ctx := context.Background()
	url := args[0]
	feed, err := s.db.FindFeedByUrl(ctx, url)
	if err != nil {
		return err
	}

	created_at := time.Now()
	updated_at := time.Now()
	followData := database.CreateFeedFollowParams{
		ID: uuid.New(),
		CreatedAt: sql.NullTime{
			Time:  created_at,
			Valid: true,
		},
		UpdatedAt: sql.NullTime{
			Time:  updated_at,
			Valid: true,
		},
		UserID: user.ID,
		FeedID: feed.ID,
	}
	s.db.CreateFeedFollow(ctx, followData)
	return nil
}

func following(s *State, c Command, user database.User) error {
	ctx := context.Background()
	feeds, err := s.db.GetFeedFollowsForUser(ctx, user.ID)
	if err != nil {
		return err
	}

	for _, v := range feeds {
		fmt.Println(v.FeedName)
	}
	return nil
}

func unfollow(s *State, c Command, user database.User) error {
	ctx := context.Background()
	url := c.args[0]
	feed, err := s.db.FindFeedByUrl(ctx, url)
	if err != nil {
		return err
	}
	deleteParams := database.DeleteFeedFollowParams{
		FeedID: feed.ID,
		UserID: user.ID,
	}
	s.db.DeleteFeedFollow(ctx, deleteParams)
	return nil
}

func aggz(timeBetweenRequests time.Duration, s *State) {
	if timeBetweenRequests == 0 {
		timeBetweenRequests = time.Minute
	}
	ticker := time.NewTicker(timeBetweenRequests)
	for ; ; <-ticker.C {
		scrapeFeeds(s)
	}
}

func createPost(s *State, post database.CreatePostParams) (database.Post, error) {
	ctx := context.Background()
	p, err := s.db.CreatePost(ctx, post)

	if err != nil {
		return database.Post{}, nil
	}
	return p, nil
}

func scrapeFeeds(s *State) {
	ctx := context.Background()
	nextFeed, err := s.db.GetNextFeedToFetch(ctx)
	if err != nil {
		fmt.Println(err)
	}
	markFeedFetchedParams := database.MarkFeedFetchedParams{
		ID: nextFeed.ID,
		LastFetchedAt: sql.NullTime{
			Time:  time.Now(),
			Valid: true,
		},
		UpdatedAt: sql.NullTime{
			Time:  time.Now(),
			Valid: true,
		},
	}
	s.db.MarkFeedFetched(ctx, markFeedFetchedParams)
	feeds, err := fetchFeed(ctx, nextFeed.Url)
	if err != nil {
		fmt.Println(err)
	}
	for _, v := range feeds.Channel.Item {
		pubTime, err := time.Parse(time.RFC1123Z, v.PubDate)
		if err != nil {
			pubTime, err = time.Parse(time.RFC1123, v.PubDate)
		}
		p := database.CreatePostParams{
			ID: uuid.New(),
			CreatedAt: sql.NullTime{
				Time:  time.Now(),
				Valid: true,
			},
			UpdatedAt: sql.NullTime{
				Time:  time.Now(),
				Valid: true,
			},
			Title: v.Title,
			Url:   v.Link,
			PublishedAt: sql.NullTime{
				Time:  pubTime,
				Valid: true,
			},
			FeedID: nextFeed.ID,
		}
		createPost(s, p)
	}
}

func invokeAgg(s *State, c Command) error {
	time_between_reqs := time.Minute
	if len(c.args) != 0 {
		du, err := time.ParseDuration(c.args[0])
		if err != nil {
			return err
		}
		time_between_reqs = du
	}
	fmt.Printf("Collecting feeds every %v\n", time_between_reqs)
	aggz(time_between_reqs, s)
	return nil
}

func browse(s *State, c Command, currentUser database.User) error {
	ctx := context.Background()
	limit := 2
	if len(c.args) != 0 {
		k, err := strconv.Atoi(c.args[0])
		if err != nil {
			return err
		}
		limit = k

	}
	arg := database.GetPostsByUserIdParams{
		UserID: currentUser.ID,
		Limit:  int32(limit),
	}
	posts, err := s.db.GetPostsByUserId(ctx, arg)
	if err != nil {
		return err
	}
	for _, v := range posts {
		fmt.Println(v.Title)
		fmt.Println(v.Description)
		fmt.Println(v.PublishedAt)
	}
	return nil
}

func main() {
	cmds := Commands{handlers: make(map[string]func(*State, Command) error)}
	cmds.register("login", handlerLogin)
	cmds.register("register", handleRegister)
	cmds.register("reset", handleReset)
	cmds.register("users", getAllUsers)
	cmds.register("agg", handleGetFeed)
	cmds.register("addfeed", middlewareLoggedIn(addFeed))
	cmds.register("feeds", getAllFeeds)
	cmds.register("follow", middlewareLoggedIn(follow))
	cmds.register("following", middlewareLoggedIn(following))
	cmds.register("unfollow", middlewareLoggedIn(unfollow))
	cmds.register("aggz", invokeAgg)
	cmds.register("browse", middlewareLoggedIn(browse))

	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, "error: not enough arguments")
		os.Exit(1)
	}

	cmdName := os.Args[1]
	cmdArgs := os.Args[2:]

	c, err := config.Read()
	if err != nil {
		fmt.Fprintln(os.Stderr, "error reading config:", err)
		os.Exit(1)
	}
	dbURL := c.DbUrl
	db, err := sql.Open("postgres", dbURL)
	dbQueries := database.New(db)
	s := State{
		config: &c,
		db:     dbQueries,
	}

	cmd := Command{name: cmdName, args: cmdArgs}
	if err := cmds.run(&s, cmd); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}

}
