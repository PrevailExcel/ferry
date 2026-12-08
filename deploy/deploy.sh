#!/usr/bin/env bash
# Builds Ferry for a Linux VPS and ships it. Run from your machine:
#   SERVER=root@your-vps-ip ./deploy/deploy.sh
set -euo pipefail

: "${SERVER:?Set SERVER, for example SERVER=root@203.0.113.10}"
APP_DIR=/var/www/html/ferry

go test ./...
GOOS=linux GOARCH=amd64 go build -o app .

rsync -az --delete public/ "$SERVER:$APP_DIR/public/"
rsync -az app "$SERVER:$APP_DIR/app.new"

ssh "$SERVER" bash -s <<REMOTE
set -euo pipefail
cd $APP_DIR
mv app.new app
chown -R ferry:ferry $APP_DIR
sudo -u ferry ./app migrate --force --seeder categories
systemctl restart ferry
sudo -u ferry ./app queue:restart
REMOTE

echo "Deployed to $SERVER"
