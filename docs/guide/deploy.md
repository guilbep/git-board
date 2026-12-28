# A board on a domain, with Helm

The chart in [`helm/`](https://github.com/guilbep/git-board/tree/main/helm) puts
the board of one repository, or the boards of whole organizations, at an address
such as `https://board.example.com`.
People log in first. There are two ways:

| `login.with` | Who comes in | What they may do |
|---|---|---|
| `forge` | everyone who sees the project at your GitLab or Forgejo, or on GitHub | what they may do there |
| `proxy` | whom your OpenID Connect provider lets in (Keycloak, Entra ID and others) | everything |

**With `forge`**, git-board never sees a password, and nobody chooses a name: the
account at the forge says who they are.

| At the forge you | On the board you |
|---|---|
| see the issues | read them, write one, comment |
| see the code too | also read a branch's changes |
| push, or have a role in `[roles]` | also set the fields and close issues |

git-board asks the forge again every 5 minutes, so a person who leaves the project
soon sees nothing. When the forge does not answer for 15 minutes, the board closes
until it does. On GitHub, a public project's board is open to everyone who has an
account there, as its issues are.

**With `proxy`**, [oauth2-proxy](https://oauth2-proxy.github.io/oauth2-proxy/)
stands in front. git-board asks each person once who they are among the board's
people, and remembers it for that login: give access to people who trust each other.

On the forge, what the board syncs is written with the one token of the server.

## What you need

- A cluster with the [Gateway API](https://gateway-api.sigs.k8s.io/), and a
  Gateway that ends TLS for the domain and takes routes from your namespace.
- A registry that the cluster pulls from.
- For `forge`, an application there:
    - on GitLab, in the group's or your own settings under Applications, with the
      scope `read_api` and the redirect address
      `https://board.example.com/login/callback`;
    - on GitHub, a GitHub App that is installed on the repository, with the same
      address as callback URL, and read access to its contents, issues and metadata.
    - on Forgejo or Gitea, an OAuth2 application (Settings, Applications), with the
      same address as redirect URI. git-board asks for the rights to read alone.

    For a Library, the GitHub App is installed on the organization.
- For `proxy`, a client at your OpenID Connect provider, with the redirect address
  `https://board.example.com/oauth2/callback`.
- A token that reads and writes the repository, and that one alone. For a Library it
  lists the organizations' repositories, and reads and writes them.

## Install

1. Choose a [release](https://github.com/guilbep/git-board/releases) after v0.19.2. Each has
   its chart and its image, for amd64 and arm64, at `ghcr.io/guilbep`.

2. Make the two Secrets. Nothing secret goes in the chart's values.

    ```sh
    kubectl create secret generic board-repository --from-file=token=token.txt
    openssl rand -hex 16 | tr -d '\n' > cookie.txt
    kubectl create secret generic board-login --from-literal=client-id=board \
      --from-file=client-secret=client-secret.txt --from-file=cookie-secret=cookie.txt
    ```

    The files must not end with a new line. With `forge`, `board-login` needs
    `client-id` and `client-secret` alone.

3. Copy `helm/example-forge.yaml`, or `helm/example.yaml` for a proxy, write your own names in it, and install:

    ```sh
    helm install board oci://ghcr.io/guilbep/charts/git-board --version 0.20.0 -f my-board.yaml
    kubectl get httproute board-git-board
    ```

4. Open the address and log in. With a proxy, choose who you write as in
   Settings › You: each person is asked once.

For a commit that is in no release, or for a registry of your own, build the image and
install the chart from a clone:

```sh
IMAGE=registry.example.com/git-board:1 make image
docker push registry.example.com/git-board:1
helm install board ./helm -f my-board.yaml \
  --set image.repository=registry.example.com/git-board --set image.tag=1
```

Without `login.enabled` the chart makes no Service and no route. The board then
opens for whoever can run `kubectl port-forward`:

```sh
kubectl port-forward deploy/board-git-board 8080:8080
```

## A Library: the boards of organizations

With `library.organizations` in place of `repository.url`, one server has the board of
each repository of these GitHub or Forgejo organizations, or GitLab groups, with their subgroups.
`helm/example-library.yaml` is a start:

```yaml
library:
  organizations: [gitlab.example.com/lab-a]
repository:
  existingSecret: board-repository
login:
  enabled: true
  with: forge
  existingSecret: board-login
```

- People log in at the forge, so `login.with` is `forge`, and all organizations are at
  one forge. Of a Forgejo, say `library.kind: forgejo`. Each person sees the projects that the forge shows them, and does in each
  what they may do there. The page says nothing of the others.
- A repository is there once it has a board: once someone ran `git board push` in a
  clone, or pressed "Start a board" on the page, below "Projects without a board". That
  button is for who pushes to the repository. While someone looks at the page, a new
  repository shows within a minute. "Look for new projects" asks at once.
- In a public project, everyone with an account at the forge can write issues and
  comments, as they can there. Who has only that can write 30 texts at once, then 6 a
  minute. `login.membersOnly: true` leaves writing to the project's own people. GitHub and
  Forgejo do not say who only reads a public project as a member: there it is who
  triages (GitHub) or pushes, or has a role in `[roles]`.
- What people write is at the forge a few seconds later, in `refs/board/*`. What is
  new comes within a minute in a project that someone looks at, and within 10 minutes
  in the others.
- The server does not copy issues to the issues of GitLab or GitHub. Run `git board
  sync` in a clone for that.
- Releases are there to read: the tags, with their notes and files. Where each one runs,
  the deployments and the sync's settings are not shown.
- It keeps a clone of each repository: give the volume the room (`persistence.size`).
  60 boards of 200 issues took about 550 MB of memory.

## A git server too, for labs that share no forge

With `forgejo.enabled`, the chart starts a [Forgejo](https://forgejo.org/) beside the
board: one install gives the git server, its login, and the board of each repository.
You make no Secret and no application by hand. `helm/example-forgejo.yaml` is a start:

```yaml
forgejo:
  enabled: true
  host: git.example.com
  organizations: [lab-a, lab-b]
login:
  enabled: true
  with: forge
httpRoute:
  enabled: true
  host: board.example.com
  parentRefs: [{ name: public, namespace: gateways, sectionName: https }]
```

Both domains go through your Gateway, and its certificate covers both.

1. **Install it.** The chart makes the organizations, private ones, and the application
   that people log in to. In each organization it makes a team `git-board`, with an account of
   that name: the board's server reads and writes the repositories with it, and it is
   no administrator.
2. **Log in to the Forgejo as its administrator**, `forge-admin`:

    ```sh
    kubectl get secret board-git-board-forgejo -o jsonpath='{.data.password}' | base64 -d
    ```

    Nobody can make an account alone. Make them under Site administration, or add your
    OpenID Connect provider there, under Authentication sources. Then put each person in a
    team of their lab.
3. **People make a repository** there, clone it, and run `git board push` once. Its board
   is on the board's domain a minute later. Or they start it there, with "Start a board".

Good to know:

- **Leave `forge-admin` to the chart.** At each start it gets the password of the Secret
  again, and git-board uses it to set the server up. With a second factor on it, that
  stops working. Make another administrator for yourself.
- **An issue has one place, the board.** The Forgejo's own issues are off in a new
  repository. So someone who may not see the code does not see the board either.
- **Clones go over https.** For ssh too, set `forgejo.ssh.enabled`. The Gateway's route
  takes https alone, so ssh has a Service of its own, `board-git-board-forgejo-ssh`, with its
  own address. Point the domain of `forgejo.ssh.host` at it. People add their keys at
  the Forgejo, under Settings.
- **The data** is in the volume `board-git-board-forgejo`: repositories, accounts, and a
  SQLite database. The key in its Secret opens what the Forgejo encrypted.
  `helm uninstall` keeps both.
- **Back it up**, with your own kubectl:

    ```sh
    git board library backup --namespace lab lab-2026-12-28.tar.gz
    git board library restore --namespace lab lab-2026-12-28.tar.gz
    ```

    The Forgejo stops while it is copied. The file has all of it, passwords too: keep it
    safe. `restore` works in a new cluster too, once the chart is installed there. It moves
    what was there to a folder in the volume, and deletes nothing. With Argo CD, turn its
    self-heal off meanwhile. A database of your own (`forgejo.extraEnv`) is not in it.
- **More settings**, as a mail server or PostgreSQL, go in `forgejo.extraEnv`, with
  [Forgejo's names](https://forgejo.org/docs/latest/admin/config-cheat-sheet/).
- **With Argo CD, or `helm template`**, make the Secret yourself and name it in
  `forgejo.existingSecret`: there the chart can't see the one it made, and would make
  another each time.
- **An authority of your own** signed the certificate? Put it in a ConfigMap, under
  `ca.crt`, and name it in `caConfigMap`. When pods don't find the domain of the
  Forgejo, `hostAliases` gives its address.

Without Kubernetes, [`git board library`](cli.md#library-the-boards-of-organizations-on-a-server)
does the same behind any proxy that ends TLS.

## Good to know

- **A forge that git-board does not know by its address** (it knows github.com,
  codeberg.org, and hosts whose name starts with gitlab, forgejo or gitea): name it in
  `.git-board.toml`, in one `[forges.<name>]` table with `sync = true`.
- **After an update** people log in again: logins are in the server's memory alone.
- **Who comes in** by a proxy is `login.groups`, `login.emailDomains`, or both. The chart
  asks for one. For groups, the provider must put them in the token: some need
  `login.extraArgs: ["--scope=openid email profile groups"]`.
- **The volume** has the clone and its board. What the board did not send to
  origin is there alone, so `helm uninstall` keeps the volume. With
  `board.postgresSecret` the board is in [PostgreSQL](datastores.md) instead.
- **One pod.** A clone has one server. An upgrade stops the old one first, so the
  board is away for some seconds.
- **What does not work there**: with `forge`, changing the project's settings, its
  people and its keys: that is a change in a clone. Either way: cutting and deploying releases, running checks,
  changing the datastore, adding a remote or a token. Each runs code or reads the
  server's own files, and answers on a person's own computer alone.
- **Security findings** kept in a clone are not shown there.

## All the settings

[`helm/values.yaml`](https://github.com/guilbep/git-board/blob/main/helm/values.yaml)
has each one, with what it is for.
