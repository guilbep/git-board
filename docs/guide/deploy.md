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

1. Build the image and push it:

    ```sh
    IMAGE=registry.example.com/git-board:1 make image
    docker push registry.example.com/git-board:1
    ```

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
    helm install board ./helm -f my-board.yaml
    kubectl get httproute board-git-board
    ```

4. Open the address and log in. With a proxy, choose who you write as in
   Settings › You: each person is asked once.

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
  clone. The server looks for new ones every 10 minutes.
- What people write is at the forge a few seconds later, in `refs/board/*`. What is
  new comes within a minute in a project that someone looks at, and within 10 minutes
  in the others.
- The server does not copy issues to the issues of GitLab or GitHub. Run `git board
  sync` in a clone for that.
- Releases, deployments and the sync's settings are not shown there.
- It keeps a clone of each repository: give the volume the room (`persistence.size`).
  60 boards of 200 issues took about 550 MB of memory.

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
