# Backup NAS

- type: nas
- rack: 10
- height: 2
- ip: 10.10.2.20

## Links
| to | port | to port | label | type |
| --- | --- | --- | --- | --- |
| [[tape-library]] | sas0 | sas0 | SAS |  |

## Services
| name | app | port | depends on | expose |
| --- | --- | --- | --- | --- |
| backups | smb |  |  |  |
