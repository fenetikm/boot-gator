# (boot.dev) Gator
A delightful CLI for following and viewing RSS feeds.

## Installation requirements
- Go (built with 1.24.4)
- Postgres

To get going:
1. Create a `gator` database in Postgres.
2. Install the package via `go install .`
3. Create a configuration file (see next)
4. Run it via `boot-gator`

## Configuration
To configure Gator, create a `.gatorconfig.json` file such as:
```json
{"db_url":"postgres://<user>:@localhost:5431/gator?sslmode=disable","current_user_name":""}
```
Where `<user>` is your Postgres user.

## Typical usage
1. Register a user with `boot-gator register <user>`. If you have registered a user before, use `boot-gator login <user>` instead
2. Add a feed with `boot-gator addfeed "<feed name>" "<feed url>"`
3. Fetch posts from feeds with `boot-gator agg 10m`

## Other commands
- `boot-gator feeds` - see a list of all feeds
- `boot-gator following` - see a list of feeds that current user is following
- `boot-gator follow <feed url>` - follow a feed for current user
- `boot-gator unfollow <feed url>` - stop following a feed for current user
- `boot-gator browse <limit>` - see latest <limit> number of posts
- `boot-gator users` - see a list of users

