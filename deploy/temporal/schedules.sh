#!/bin/sh
# Makes the eight sync schedules and the daily stats schedule, then starts the
# backfills now: both 1 year runs and 85 days of stats.
# Safe to run again: each schedule is deleted and made fresh, and every row is
# an upsert. Runs already going keep going.
#
# Cron times are UTC and staggered so no two schedules start together.
# Own posts on the hour, collabs 30 minutes later.
set -eu

ACCOUNT_ID=${ACCOUNT_ID:-3} # alppouch's accounts.id, not the IG user ID

fly proxy 7233 alp-temporal.flycast -a alp-temporal >/dev/null &
PROXY=$!
trap 'kill $PROXY' EXIT
sleep 3

# schedule <name> <cron> <collabs> <lookback days>
schedule() {
	temporal schedule delete --schedule-id "$1" >/dev/null 2>&1 || true
	temporal schedule create \
		--schedule-id "$1" --cron "$2" \
		--workflow-id "$1" --type Sync --task-queue igsync \
		--input "{\"AccountID\":$ACCOUNT_ID,\"Collabs\":$3,\"LookbackDays\":$4}"
	echo "made $1"
}

schedule sync-own-12h '0 0,12 * * *' false 1  # 00:00 and 12:00
schedule sync-own-1d  '0 6 * * *'    false 7  # 06:00
schedule sync-own-1w  '0 3 * * 1'    false 30 # Monday 03:00
schedule sync-own-1m  '0 9 1 * *'    false 365 # the 1st, 09:00

schedule sync-collabs-12h '30 0,12 * * *' true 1
schedule sync-collabs-1d  '30 6 * * *'    true 7
schedule sync-collabs-1w  '30 3 * * 1'    true 30
schedule sync-collabs-1m  '30 9 1 * *'    true 365

# 10:00 is a couple of hours after Meta's Pacific day ends
temporal schedule delete --schedule-id daily-stats >/dev/null 2>&1 || true
temporal schedule create \
	--schedule-id daily-stats --cron '0 10 * * *' \
	--workflow-id daily-stats --type DailyStats --task-queue igsync \
	--input "{\"AccountID\":$ACCOUNT_ID,\"Days\":3}"
echo "made daily-stats"

# The 1 year runs, now. This is the backfill.
temporal schedule trigger --schedule-id sync-own-1m
temporal schedule trigger --schedule-id sync-collabs-1m
echo "started the 1 year runs"

# Meta's docs say it keeps 90 days of stats; 85 is the most we've tested. Last,
# because this errors if the backfill is still running from an earlier go.
temporal workflow start \
	--workflow-id daily-stats-backfill --type DailyStats --task-queue igsync \
	--input "{\"AccountID\":$ACCOUNT_ID,\"Days\":85}"
echo "started the stats backfill"
