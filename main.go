package main

import (
	"context"
	"database/sql"
	"encoding/xml"
	"errors"
	"fmt"
	"html"
	"io"
	"log"
	"net/http"
	"os"
	"strconv"
	"time"

	"github.com/fenetikm/boot-gator/internal/config"
	"github.com/fenetikm/boot-gator/internal/database"
	"github.com/google/uuid"
	_ "github.com/lib/pq"
)

type state struct {
	config *config.Config
	db     *database.Queries
}

type command struct {
	name string
	args []string
}

type commands struct {
	handlers map[string]func(*state, command) error
}

func (c *commands) run(s *state, cmd command) error {
	if fn, ok := c.handlers[cmd.name]; ok {
		return fn(s, cmd)
	}

	return errors.ErrUnsupported
}

func (c *commands) register(name string, f func(*state, command) error) {
	c.handlers[name] = f
}

func handlerRegister(s *state, cmd command) error {
	if len(cmd.args) == 0 {
		return errors.New("Missing user name in args")
	}

	currentTime := time.Now()
	createUserParams := database.CreateUserParams{
		ID:        uuid.New(),
		CreatedAt: currentTime,
		UpdatedAt: currentTime,
		Name:      cmd.args[0],
	}

	_, err := s.db.CreateUser(context.Background(), createUserParams)
	if err != nil {
		return errors.New("Could not create user")
	}

	err = s.config.SetUser(cmd.args[0])

	fmt.Println("User was created")

	return nil
}

func handlerLogin(s *state, cmd command) error {
	if len(cmd.args) == 0 {
		return errors.New("Missing user name in args")
	}

	_, err := s.db.GetUser(context.Background(), cmd.args[0])
	if err != nil {
		fmt.Println("User does not exist")
		os.Exit(1)
	}

	err = s.config.SetUser(cmd.args[0])
	if err != nil {
		return errors.New("Could not set user name")
	}

	fmt.Println("User name has been set")

	return nil
}

func handlerReset(s *state, cmd command) error {
	err := s.db.DeleteUsers(context.Background())
	if err != nil {
		fmt.Println("Could not delete users")
		os.Exit(1)
	}

	fmt.Println("Users deleted")

	return nil
}

func handlerUsers(s *state, cmd command) error {
	users, err := s.db.GetUsers(context.Background())
	if err != nil {
		fmt.Println("Could not get users")
		os.Exit(1)
	}

	for _, user := range users {
		post := ""
		if user.Name == s.config.CurrentUserName {
			post = " (current)"
		}
		fmt.Printf("* %s%s\n", user.Name, post)
	}

	return nil
}

type RSSItem struct {
	Title       string `xml:"title"`
	Link        string `xml:"link"`
	Description string `xml:"description"`
	PubDate     string `xml:"pubDate"`
}

type RSSFeed struct {
	Channel struct {
		Title       string    `xml:"title"`
		Link        string    `xml:"link"`
		Description string    `xml:"description"`
		Item        []RSSItem `xml:"item"`
	} `xml:"channel"`
}

func fetchFeed(ctx context.Context, feedURL string) (*RSSFeed, error) {
	// Create a context with timeout
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()

	// Create request with context
	req, err := http.NewRequestWithContext(ctx, "GET", feedURL, nil)
	if err != nil {
		fmt.Printf("Error creating request: %v\n", err)
		os.Exit(1)
	}

	req.Header.Set("User-Agent", "gator")

	// Make the request
	client := &http.Client{}
	resp, err := client.Do(req)
	if err != nil {
		fmt.Printf("Error making request: %v\n", err)
		os.Exit(1)
	}
	defer resp.Body.Close()

	data, err := io.ReadAll(resp.Body)
	if err != nil {
		log.Fatalln("Couldn't read xml from body")
	}

	var feed RSSFeed
	err = xml.Unmarshal([]byte(data), &feed)
	if err != nil {
		log.Fatalln("Error unmarhsalling feed")
	}

	feed.Channel.Description = html.UnescapeString(feed.Channel.Description)
	feed.Channel.Title = html.UnescapeString(feed.Channel.Title)
	for i, item := range feed.Channel.Item {
		feed.Channel.Item[i].Description = html.UnescapeString(item.Description)
		feed.Channel.Item[i].Title = html.UnescapeString(item.Title)
	}

	return &feed, nil
}

func handlerAgg(s *state, cmd command) error {
	if len(cmd.args) < 1 {
		log.Fatalln("Missing time duration")
	}

	timeBetween, err := time.ParseDuration(cmd.args[0])
	if err != nil {
		log.Fatalln("Could not parse time duration argument.")
	}
	fmt.Printf("Collecting feeds every %s\n", timeBetween)

	ticker := time.NewTicker(timeBetween)
	for ; ; <-ticker.C {
		err = scrapeFeeds(s)
		if err != nil {
			log.Fatalln("Could not scrape feeds.")
		}
		fmt.Println("...")
		os.Exit(1)
	}
}

func handlerAddFeed(s *state, cmd command, user database.User) error {
	if len(cmd.args) < 2 {
		log.Fatalln("Need name and url arguments.")
	}

	currentTime := time.Now()
	feedParams := database.CreateFeedParams{
		ID:        uuid.New(),
		CreatedAt: currentTime,
		UpdatedAt: currentTime,
		Name:      cmd.args[0],
		Url:       cmd.args[1],
		UserID:    user.ID,
	}

	feed, err := s.db.CreateFeed(context.Background(), feedParams)
	if err != nil {
		log.Fatalln("Could not create feed")
	}

	feedFollowParams := database.CreateFeedFollowParams{
		ID:        uuid.New(),
		CreatedAt: currentTime,
		UpdatedAt: currentTime,
		UserID:    user.ID,
		FeedID:    feed.ID,
	}
	feedFollow, err := s.db.CreateFeedFollow(context.Background(), feedFollowParams)
	if err != nil {
		log.Fatalln("Could not create feed follow.")
	}

	fmt.Println(feedFollow.FeedName)
	fmt.Println(feedFollow.UserName)

	return nil
}

func handlerListFeeds(s *state, cmd command) error {
	feeds, err := s.db.GetFeeds(context.Background())
	if err != nil {
		log.Fatalln("Could not get list of feeds")
	}

	for _, feed := range feeds {
		fmt.Println(feed.Name)
		fmt.Println(feed.Url)
		author, err := s.db.GetUserByID(context.Background(), feed.UserID)
		if err != nil {
			log.Fatalln("Could not get author")
		}
		fmt.Println(author.Name)
	}

	return nil
}

func handlerFollow(s *state, cmd command, user database.User) error {
	if len(cmd.args) < 1 {
		log.Fatalln("Missing url argument.")
	}

	feed, err := s.db.GetFeedByURL(context.Background(), cmd.args[0])
	if err != nil {
		log.Fatalln("No feed with that URL")
	}

	currentTime := time.Now()
	feedFollowParams := database.CreateFeedFollowParams{
		ID:        uuid.New(),
		CreatedAt: currentTime,
		UpdatedAt: currentTime,
		UserID:    user.ID,
		FeedID:    feed.ID,
	}
	feedFollow, err := s.db.CreateFeedFollow(context.Background(), feedFollowParams)
	if err != nil {
		log.Fatalln("Could not create feed follow.")
	}

	fmt.Println(feedFollow.FeedName)
	fmt.Println(feedFollow.UserName)

	return nil
}

func handlerFollowing(s *state, cmd command, user database.User) error {
	feeds, _ := s.db.GetFeedFollowsForUser(context.Background(), user.ID)

	for _, feed := range feeds {
		fmt.Println(feed.FeedName)
	}

	return nil
}

func handlerUnfollow(s *state, cmd command, user database.User) error {
	if len(cmd.args) < 1 {
		log.Fatalln("Missing url argument.")
	}

	feed, err := s.db.GetFeedByURL(context.Background(), cmd.args[0])
	if err != nil {
		log.Fatalln("No feed with that URL")
	}

	deleteParams := database.DeleteFeedFollowParams{
		UserID: user.ID,
		FeedID: feed.ID,
	}
	err = s.db.DeleteFeedFollow(context.Background(), deleteParams)
	if err != nil {
		log.Fatalln("Could not delete feed follow.")
	}

	return nil
}

func handlerBrowse(s *state, cmd command, user database.User) error {
	limit := 2
	if len(cmd.args) > 0 {
		limit, _ = strconv.Atoi(cmd.args[0])
	}

	postParams := database.GetPostsForUserParams{
		UserID: user.ID,
		Limit:  int32(limit),
	}
	posts, err := s.db.GetPostsForUser(context.Background(), postParams)
	if err != nil {
		log.Fatalln("Could not get posts for user.")
	}

	for _, post := range posts {
		fmt.Println(post.Title)
		fmt.Println(post.Description.String)
		fmt.Println("---")
	}

	return nil
}

func scrapeFeeds(s *state) error {
	feed, err := s.db.GetNextFeedToFetch(context.Background())
	if err != nil {
		fmt.Println("No next feed")
		return errors.New("Feed error")
	}

	err = s.db.MarkFeedFetched(context.Background(), feed.ID)
	if err != nil {
		fmt.Println("Could not mark feed as fetched")
		return errors.New("Feed error")
	}

	fmt.Printf("Fetching from feed: %s\n", feed.Name)
	fetchedFeed, err := fetchFeed(context.Background(), feed.Url)
	if err != nil {
		fmt.Println("Could not fetch feed")
		return errors.New("Feed error")
	}

	currentTime := time.Now()
	for _, item := range fetchedFeed.Channel.Item {
		pubDate, err := time.Parse("Mon, 02 Jan 2006 15:04:05 -0700", item.PubDate)
		if err != nil {
			fmt.Printf("Could not convert published date %s\n", item.PubDate)
			continue
		}
		postParams := database.CreatePostParams{
			ID:          uuid.New(),
			CreatedAt:   currentTime,
			UpdatedAt:   currentTime,
			Title:       item.Title,
			Url:         item.Link,
			Description: sql.NullString{String: item.Description, Valid: item.Description != ""},
			PublishedAt: pubDate,
			FeedID:      feed.ID,
		}
		_, err = s.db.CreatePost(context.Background(), postParams)
		if err != nil {
			fmt.Printf("Could not store post.")
		}
		fmt.Println(item.Title)
		fmt.Println(item.PubDate)
	}

	return nil
}

func middlewareLoggedIn(handler func(s *state, cmd command, user database.User) error) func(*state, command) error {
	return func(s *state, c command) error {
		user, err := s.db.GetUser(context.Background(), s.config.CurrentUserName)
		if err != nil {
			log.Fatalln("User not logged in.")
		}

		return handler(s, c, user)
	}
}

func main() {
	c, err := config.Read()
	if err != nil {
		fmt.Println("err %v", err)
		return
	}

	db, err := sql.Open("postgres", c.DbURL)
	if err != nil {
		fmt.Println("Can't connect to DB")
		os.Exit(1)
	}

	dbQueries := database.New(db)

	s := state{
		config: &c,
		db:     dbQueries,
	}

	cmds := commands{
		handlers: make(map[string]func(*state, command) error),
	}
	cmds.register("login", handlerLogin)
	cmds.register("register", handlerRegister)
	cmds.register("reset", handlerReset)
	cmds.register("reset", handlerReset)
	cmds.register("users", handlerUsers)
	cmds.register("agg", handlerAgg)
	cmds.register("addfeed", middlewareLoggedIn(handlerAddFeed))
	cmds.register("feeds", handlerListFeeds)
	cmds.register("follow", middlewareLoggedIn(handlerFollow))
	cmds.register("following", middlewareLoggedIn(handlerFollowing))
	cmds.register("unfollow", middlewareLoggedIn(handlerUnfollow))
	cmds.register("browse", middlewareLoggedIn(handlerBrowse))

	args := os.Args
	if len(args) < 2 {
		fmt.Println("not enough args")
		os.Exit(1)
	}

	argCmd := command{
		name: args[1],
		args: args[2:],
	}

	err = cmds.run(&s, argCmd)
	if err != nil {
		fmt.Println("Could not run command", argCmd.name)
		os.Exit(1)
	}
}
