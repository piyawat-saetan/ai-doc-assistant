# User roles and permissions

Each user account has one role per branch.

## Roles

| Action | Front desk | Front-desk lead | Doctor / Nurse | Administrator |
|---|---|---|---|---|
| Register and edit patients | ✔ | ✔ | View only | ✔ |
| Change a patient's ID number | | | | ✔ |
| Merge duplicate patients | | | | ✔ |
| Book, reschedule, cancel | ✔ | ✔ | | ✔ |
| Cancel a checked-in appointment | | ✔ | | ✔ |
| Undo a no-show | | ✔ | | ✔ |
| Check in, manage queue | ✔ | ✔ | Call queue only | ✔ |
| Reports | | ✔ | Own rows only | ✔ |
| Settings (doctors, holidays, reminders, users) | | | | ✔ |

## Add a user

Administrators: **Settings → Users → Add user**. Enter the name, email, role and branches. The new user receives an email to set their password.

## Remove access

Do not delete users who have left; click **Deactivate**. Their name stays in the history of the records they changed.
