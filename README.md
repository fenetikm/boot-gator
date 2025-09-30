# (boot.dev) Gator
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
{"db_url":"postgres://<user>:@localhost:5432/gator?sslmode=disable","current_user_name":""}
```
Where `<user>` is your Postgres user.

## Usage
TBD.
