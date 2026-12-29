# DG Set Service &amp; CPCB Emission Log

A free, single-binary tool for diesel-generator **AMC and O&amp;M firms**: an append-only running-hour and fuel log per genset, a service schedule on the hours clock and the calendar clock at once, the State Pollution Control Board **RECD retrofit** duty worked out from size, age and running hours, and the **Consent to Operate** renewal tracked against the 2026 rules.

It runs on your own machine, serves a small web interface from the binary itself, and stores everything in one local JSON file. It makes **no outbound network call of any kind**. No certificate, consent or test report is ever uploaded.

Part of **Open MSME** — free, offline tools for micro and small businesses.

## What it does

A genset AMC firm has to track running hours for service, emission and noise norms for the Pollution Control Board, and the site's Consent to Operate — and a breach now draws CPCB action. In a notebook, the set that lapses is the one nobody was watching. Put every genset in, and the tool does four things:

- **An append-only running-hour &amp; fuel log.** Every reading and service is a dated line. No edit, no delete: a mistake is corrected by a new line that supersedes the old one, which stays visible, struck through. Current hours and totals are **derived by replaying** the lines that still stand — so a correction entered late gives the same answer as one entered in order. Each line is **hash-chained** (SHA-256, versioned canonical form), and the tool re-walks the chain and names the first altered line.
- **A service schedule on two clocks.** Due every so many running hours OR so many months, whichever first — the tool takes the worse. Where a clock cannot be judged (no service on record, no hour reading, a meter that went backwards) it says so and never reads as "serviced".
- **The RECD retrofit duty**, computed per genset from size, age and running hours against the direction loaded for its state. Where no rule is loaded, it says *check your board* — never "not required".
- **The Consent to Operate**, with the 2026 "valid until cancelled" change handled: three separate dates (granted, printed-valid-until, fee-paid-until), watching whichever you recorded.

## Who it's for

Diesel-generator **AMC and O&amp;M firms** in India — the people who service other businesses' gensets and carry the compliance paperwork. Just as useful for a single site with two or three sets: each set carries its own hours, service clock, retrofit standing and consent.

## The named rules it implements

Figures and citations live in one file, `internal/dgset/params.go`. Every state rule carries its own source and order date and starts **unconfirmed**; a verdict from an unconfirmed rule is stamped so. Sources were read on **22 December 2026** — confirm each against the current direction of your own board before acting.

| Rule the tool implements | Instrument / source | Source date |
| --- | --- | --- |
| New diesel gensets up to 800 kW are certified to CPCB IV+ at manufacture | G.S.R. 804(E), 3 November 2022 | notification 2022-11-03 |
| Gensets above 800 kW follow separate emission standards | G.S.R. 489(E), 9 July 2002 | notification 2002-07-09 |
| A Consent to Operate, once granted, stays valid until cancelled; a one-time fee may cover 5–25 years; older consents may still print a fixed validity date | Consent Guidelines as amended by G.S.R. 63(E), 23 January 2026 — [scconline summary](https://www.scconline.com/blog/post/2026/01/30/government-amends-consent-guidelines-2026/), [PPCC notification PDF](https://dste.py.gov.in/ppcc/pdf/Notification/Water%20Pollution%20(Grant,%20Refusal%2023.01.2026.pdf) | read 2026-12-22 |
| Common useful-life framing: a set more than 5 years old and within useful life (15 years or 50,000 running hours, whichever earlier); min RECD capture 70% | CPCB / SPCB directions (Maharashtra, Meghalaya, Uttarakhand) — [TeamLease RegTech note](https://teamleaseregtech.com/updates/article/58894/directions-for-controlling-emissions-from-diesel-generator-dg-sets/) | read 2026-12-22 |
| **Maharashtra** RECD: 61–800 kW, 90 days | MPCB revised directions — [TeamLease RegTech](https://teamleaseregtech.com/updates/article/60657/maharashtra-pcb-revised-the-directions-for-retrofitting-emission-contr) | order 2026-10-21 |
| **Assam** RECD: 61–800 kW; 180 days in non-attainment cities, 1 year elsewhere | PCBA notification — [TeamLease RegTech](https://teamleaseregtech.com/updates/article/61839/pcba-issued-a-notification-regarding-control-of-emissions-from-in-use-/) | order 2026-11-26 |
| **Uttarakhand** RECD: 19–800 kW made before 1 July 2023, 6 months | UKPCB notice — [TeamLease RegTech](https://teamleaseregtech.com/updates/article/62298/ukpcb-issued-notice-to-all-industries-commercial-establishments-instit/) | order 2026-11-17 |
| **Karnataka** RECD: 61–800 kW (no dated deadline seeded — enter your board's) | KSPCB order — [Corpseed](https://www.corpseed.com/law-update/kspcb-makes-recd-retrofitting-mandatory-for-dg-sets-in-karnataka) | read 2026-12-22 |

The service intervals the tool starts with (500 running hours / 12 months, warn within 50 hours) are **an operational convention, not a statutory figure** — your engine maker's schedule is the real one, and it is editable per genset.

## Install and run

One binary, nothing outside the Go standard library. With Go 1.25 or later:

```sh
# build it once, then run the binary anywhere
go build -o dg-set-service-cpcb-emission-log .
./dg-set-service-cpcb-emission-log

# or run it straight from the source directory
go run .

# choose a different port or data file
./dg-set-service-cpcb-emission-log -addr 127.0.0.1:8137 -data ~/dg-fleet.json
```

Then open <http://127.0.0.1:8080/>.

| Flag | Default | Meaning |
| --- | --- | --- |
| `-addr` | `127.0.0.1:8080` | Address to listen on. Loopback only, so the tool is not reachable from your network. |
| `-data` | `./dg-set-service-cpcb-emission-log-data.json` | Path to the local data file. |

Run the tests with `go test ./...`.

Start by adding a genset under **Add or edit a genset**, set its state, then load the shipped retrofit rule for that state under **Emission &amp; RECD** and confirm it against your board. Log the genset's running hours under **Hour &amp; fuel log**.

## Where your data is stored

In the single JSON file named by `-data`: your gensets, the append-only log, your state rules and your settings. The path is printed at startup and shown in the interface. **Back it up by copying that one file.** It is written with owner-only permissions and written atomically, so an interrupted write cannot corrupt the log; an empty or truncated file is refused on start rather than opened as new.

The file holds a business's gensets, serial numbers and running hours. It is readable by its owner and nobody else. Identifiers never appear in logs or in export filenames. **No certificate, consent or test report is ever uploaded or stored** — each record holds a reference to where the paper is kept, and the tool never reads it. Nothing leaves your machine: no account, no telemetry, no update check, no third-party script or font, no connection to any pollution-board portal.

## Scope and accuracy — what it does NOT do

- **It does not confirm any rule for you.** Every retrofit rule starts unconfirmed and its verdicts are stamped unconfirmed until you tick it, having checked it against your board's current direction.
- **It ships no rule for states it could not source**, including the Delhi-NCR / CAQM generator rules. A genset in such a state reports *no rule loaded, check your board* — never "not required". An empty or missing rule is never read as a clearance.
- **It is not a national rule.** Retrofit directions differ by state in size band, vintage and deadline; the tool holds one rule per state and you own them.
- **It does not judge a set outside the loaded rule.** A set above 800 kW, or newer than a rule reaches, or past its useful life, is reported as outside the rule — which is not a clearance; sets above 800 kW follow separate standards and a set past useful life is to be replaced or phased out.
- **Running hours are kept in whole hours.** This is fine for the 50,000-hour useful-life threshold; read your own meter for a finer figure.
- **It emits no statutory form or register in a prescribed layout.** The CSV exports use this tool's own working columns, for carrying a record to a spreadsheet or a board — check them against any prescribed format before filing.
- It is not legal advice, not a filing service, and connected to no government system. Confirm every date, size band, deadline and consent rule with your State Pollution Control Board, the CPCB and your engine maker before you act.

MIT licensed.
