# Plan: manual test runs — a person clicks a test through the real UI

| | |
|---|---|
| **Basis** | [Roadmap](https://github.com/tycheg/reasonr-compiler/blob/main/docs/roadmap.md), item 43. The author's requirements of 2026-12-08:<ul><li>a list of tests to check by hand, made by hand or from a commit or a diff;</li><li>the list opens in its own tab; a test is chosen; its steps are shown with check marks;</li><li>the app opens in another tab, and the tester (a product engineer) clicks the test through by hand;</li><li>each step gets its check mark as the tester reaches it;</li><li>the goal is that a person checks the real UX.</li></ul> |
| **Status** | Draft 2026-12-08, starts after plan 0035 |
| **Branch** | — |

---

## 1. The idea: a manual driver

A test already runs on the `memory`, `api` and `web` drivers (RFC §27.3). The `web` driver executes every `when` command through a place on a screen (§22.10): it opens the screen, fills the inputs and submits.

**The `manual` driver** works in the same way, except that a person does the steps. It shows the person what to do and waits for the engine to see it done:

```sh
reasonrd test --driver manual src                       # every test, chosen in the checklist
reasonrd test --driver manual --affected main src       # the tests the changes since main affect (§27.4)
reasonrd test --driver manual Booking/tests/request.test.rr:58
```

Like any driver, the run uses a server in test mode (its own, or `--url`) and gives each test an ephemeral tenant. The report has the usual format (`--format json`), with driver `manual`.

## 2. What the tester sees

**The checklist tab** (`/_manual/` on the test server):

1. **The list of the run's tests** with their status: not started, running, passed, failed, skipped. The run gets its tests in one of these ways:
   - by name or file in the command line;
   - by `--affected <rev>`, from a commit or a diff;
   - by ticking tests in the list.
2. **The chosen test's steps**, each with a check mark:
   - `given` steps run at once through the test API, as for the `web` driver, and are ticked by the system;
   - each `when` command says who acts and where: "**Rider** (Emma) in **Rider → Home**: `Book` — pickup *110 Congress Ave*, class *Comfort*". It names the actor, the app, the screen, the place and the test's values as hints;
   - `then` checks are listed under their step.
3. **"Open the app as Rider"** opens the app in a new tab, signed in as that step's actor in the test's tenant, through the portal (plan 0035, P1). A test with several actors (a rider and a driver) gets a tab per actor. Each tab already keeps its own session.
4. **Buttons for each test:** pass, fail, skip, restart, and a note on the UX, such as "the button is hidden under the keyboard".

## 3. How a check mark appears

The engine knows each command that comes from an app: `POST /app/{app}/{screen}/{node}` names the place, and the caller and the tenant are known.

1. **A `when` step is reached** when a command with the step's method, by the step's actor, succeeds in the test's tenant.
   - The place it came from is shown. A different place from the one suggested is not an error.
   - **The values:** the step compares the arguments with the test's. If they differ, the step is ticked with a warning "done with other values", and its `then` checks run anyway.
2. **`then` checks run by themselves** right after the step, through the test API:
   - queries, errors and notifications to the initiator, as the user got them (the runtime's receipts, pilot plan F16);
   - notifications to other actors and external requests.

   Each check gets its own mark. A failed one shows the expected and the actual value.
3. **New entities keep the test's ids.** The runtime takes a created entity's id from the test, as the `web` driver already does (`window.__reasonr.target`). So `[r].Book(…)` creates the ride `r`, and the later steps about `r` find it.
4. **Steps a person cannot do run by themselves** when the tester reaches them, with a "the system did it" mark:
   - `clock(…)`, which moves the test's virtual clock;
   - the answers of external systems (`.as(matching)`);
   - `meanwhile`.
5. **An error the test expects** (`then … fails with`) is reached when the command fails with that error, and the UI showed it. The runtime's receipts say so.

The checklist follows the engine live, over the same WebSocket notifications the apps use.

## 4. Results

- **The run's report:**
  - a test passes when all its steps and checks are ticked and the tester presses "pass";
  - a test fails if a check failed or the tester pressed "fail";
  - the tester's notes go into the report.
- **The coordinator.** A run of several testers goes through the coordinator of plan 0018: a job is "a test × the manual driver", and a tester takes the next one. A run left unfinished keeps its results.
- **No coverage.** Manual runs do not count towards `--coverage`. They check the experience, not the logic.

## 5. Decisions to make

| | Question | Proposal |
|---|---|---|
| M1 | Where the checklist lives | A page of the engine's test mode, built in `reasonr-web` like the portal |
| M2 | Different values entered | Tick with a warning; the `then` checks decide |
| M3 | A saved list of tests | A run is made from names, files, `--affected` or ticks in the page. A list file in the project only if needed |
| M4 | Steps through a place the test does not suggest | Allowed: the person may find another way, and the report names the place |

## 6. Stages

| Stage | Result | Done when |
|---|---|---|
| T1. The driver | `--driver manual`: the given steps through the test API, waiting for each `when` command in the tenant, the `then` checks, the test's ids for new entities | A pilot booking test is clicked through in the Rider app and every step is ticked |
| T2. The checklist | The page: the list, the steps with hints and live marks, "open the app as", the buttons and notes | A product engineer runs `--affected main` and checks the changed screens |
| T3. Several actors and the system's steps | A tab per actor, `clock`, the answers of external systems | A ride from booking to the end with a rider and a driver in two tabs |
| T4. The coordinator | Manual jobs in the queue of plan 0018, several testers, the report | Two testers share a run |
