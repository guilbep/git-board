# A board on a domain, with Helm

The chart in [`helm/`](https://github.com/guilbep/git-board/tree/main/helm) puts
the board of one repository at an address such as `https://board.example.com`.
git-board has no login of its own, so the chart puts one in front:
[oauth2-proxy](https://oauth2-proxy.github.io/oauth2-proxy/), with your OpenID
Connect provider (Keycloak, Entra ID, GitLab and others).

Each person who logs in writes under their own name: git-board asks once who
they are, and remembers it for that login. They choose among the board's people,
so give access to people who trust each other. On the forge, what the board syncs
is written with the one token of the server.

## What you need

- A cluster with the [Gateway API](https://gateway-api.sigs.k8s.io/), and a
  Gateway that ends TLS for the domain and takes routes from your namespace.
- A registry that the cluster pulls from.
- A client at your OpenID Connect provider, with the redirect address
  `https://board.example.com/oauth2/callback`.
- A token that reads and writes the repository, and that one alone.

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

    The files must not end with a new line.

3. Copy `helm/example.yaml`, write your own names in it, and install:

    ```sh
    helm install board ./helm -f my-board.yaml
    kubectl get httproute board-git-board
    ```

4. Open the address, log in, and choose who you write as in Settings › You.
   Each person is asked once.

Without `login.enabled` the chart makes no Service and no route. The board then
opens for whoever can run `kubectl port-forward`:

```sh
kubectl port-forward deploy/board-git-board 8080:8080
```

## Good to know

- **Who comes in** is `login.groups`, `login.emailDomains`, or both. The chart
  asks for one. For groups, the provider must put them in the token: some need
  `login.extraArgs: ["--scope=openid email profile groups"]`.
- **The volume** has the clone and its board. What the board did not send to
  origin is there alone, so `helm uninstall` keeps the volume. With
  `board.postgresSecret` the board is in [PostgreSQL](datastores.md) instead.
- **One pod.** A clone has one server. An upgrade stops the old one first, so the
  board is away for some seconds.
- **What does not work there**: cutting and deploying releases, running checks,
  changing the datastore, adding a remote or a token. Each runs code or reads the
  server's own files, and answers on a person's own computer alone.
- **Security findings** kept in a clone are not shown there.

## All the settings

[`helm/values.yaml`](https://github.com/guilbep/git-board/blob/main/helm/values.yaml)
has each one, with what it is for.
