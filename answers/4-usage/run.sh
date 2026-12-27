#!/bin/sh
set -eu
cd "$(dirname "$0")"
go run . -root ../.. > ../4-usage.csv
