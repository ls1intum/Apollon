---
"@tumaet/server": patch
---

Deployments now take a verified database backup every day and, after each successful backup, delete backups older than 14 days, so the whole database or a single shared diagram can be restored after a failure without bringing back diagrams deleted since.
