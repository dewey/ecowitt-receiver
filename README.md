# ecowitt-receiver

This program saves the data of your Ecowitt weather station in your own Postgres database. The station sends its readings to the program, for example once a minute. You can look at them in Grafana and compare this year with last year.

It can also import old readings from Weather Underground, if your station has sent data there before.

![The Grafana dashboard with temperature and rain of this year and last year](grafana/dashboard.png)

## What you need

- An Ecowitt station that can upload to a custom server (called "Customized" in the Ecowitt app)
- A Postgres database
- Docker
- Grafana, if you want the dashboard

## Settings

| Variable | Needed | What it is |
| --- | --- | --- |
| `DATABASE_URL` | yes | Address of the database with user and password |
| `WEATHER_PATH` | yes | Secret path the station sends to. Choose a short random one, such as `/k3v9x2m7q4` |
| `WEATHER_PASSKEY` | yes | The passkey of your station. See below how to find it |
| `WUNDERGROUND_STATION_ID` | only for the import | Your station ID on Weather Underground |
| `WUNDERGROUND_API_KEY` | only for the import | Your key from <https://www.wunderground.com/member/api-keys> |

## Set up the station

In the Ecowitt app, open your station and go to Others, DIY Upload Servers, Customized. Enter:

| Field | Value |
| --- | --- |
| Protocol | Ecowitt |
| Server | Host name or IP address of your server |
| Path | The value of `WEATHER_PATH` |
| Port | The port the program can be reached on, `8080` in the example below |
| Interval | 60 seconds |

The station can only use plain HTTP. It cannot use HTTPS and does not follow redirects. Keep host and path short, because some stations cut off long values.

## Find the passkey

The station sends its passkey with every upload, and you cannot choose it. To see it, run this on your server before you start the program:

```sh
nc -l 8080
```

Wait for the next upload. The passkey is the text between `PASSKEY=` and the next `&`. Then stop `nc` with Ctrl+C.

## Run it

Create an empty database. The program creates its table when it starts.

Put the settings in a file named `.env`:

```sh
DATABASE_URL=postgres://user:password@host:5432/weather
WEATHER_PATH=/k3v9x2m7q4
WEATHER_PASSKEY=your-passkey
WUNDERGROUND_STATION_ID=
WUNDERGROUND_API_KEY=
```

Build the image and start it:

```sh
docker build -t ecowitt-receiver .
docker run -d --name ecowitt-receiver --restart unless-stopped \
  --env-file .env -p 8080:8080 ecowitt-receiver
```

Check the log with `docker logs ecowitt-receiver`. If it says `wrong passkey`, `WEATHER_PASSKEY` does not match your station.

## Import old data

```sh
docker exec ecowitt-receiver /ecowitt-receiver backfill -from 2025-01-01
```

This imports every day up to yesterday. Use `-to` to choose another last day.

- You can run it again. It does not create duplicates, and it skips times for which the station has already sent data.
- Weather Underground allows 1500 requests per day. One request imports one day.
- If the import stops with an error, the message says which `-from` to use to continue.

## Grafana dashboard

The dashboard is in [`grafana/ecowitt-receiver.json`](grafana/ecowitt-receiver.json).

1. In Grafana, add a PostgreSQL data source for the database. Name it `Weather`. The dashboard looks for this name.
2. Go to Dashboards, New, Import and upload the file.

## Metrics

Prometheus metrics are at `/metrics` on port 9090. Do not make this port public. Alert rules are in [`prometheus/ecowitt-receiver.yml`](prometheus/ecowitt-receiver.yml). They expect a Prometheus job named `ecowitt-receiver`.

## The data

All values are metric. The table `reading` has one row per reading. The column `source` is `station` for uploads and `wunderground` for imported data. The column `raw` keeps everything the station sent, except the passkey.

The view `reading_day` has one row per day. Days start at midnight in the time zone `Europe/Vienna`. If you live elsewhere, change it in `schema.sql` and in the dashboard file.

## Tests

```sh
go test ./...
```

Set `TEST_DATABASE_URL` to a Postgres address to also run the database tests.

## License

[AGPL-3.0](LICENSE)
