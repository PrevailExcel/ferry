#!/usr/bin/env bash
# Updates Ferry on the server. Run on the VPS, as root:
#   cd /var/www/html/ferry && sudo ./deploy/update.sh
set -euo pipefail
cd /var/www/html/ferry

git pull --ff-only
export PATH=$PATH:/usr/local/go/bin
go build -o app.new .
mv app.new app
chown -R ferry:ferry /var/www/html/ferry
sudo -u ferry ./app migrate --force --seeder categories
cp deploy/ferry.service deploy/ferry-worker.service /etc/systemd/system/
cp deploy/ferry.cron /etc/cron.d/ferry
systemctl daemon-reload
systemctl restart ferry ferry-worker

echo "Ferry updated to $(git log --oneline -1)"
