# 시청 (Sicheong) / City hall
> Go project to learn ([CRUD](https://en.wikipedia.org/wiki/Create,_read,_update_and_delete)).

# Background
Before, focused on the basics in Go and wrote a Hackernews CLI.
Had also done basic, static sites, with HTML, CSS and JavaScript.
Now, a simple CRUD project, in Go.

Wrote some basic CSS rules and for the rest used Pico CSS framework.
Instead a lot of time was used to learn about authentication and deployment.

Authentication should has quite some room for improvement, but deployment feels alright.

Researched usage of an ORM or SQL query builder such as GORM, ent, sqlc, sqlx, sqirrel and the likes.
Experiemented with GORM a bit, but reverted to pure SQL queries as it seemed to both make it easier and harder.

Also considered using PostgreSQL, instead of SQLite, as that's what "real projects" do. Instead decided to double down on SQLite and learn how to make it work.
Deployed the database on 3 persistent volumes on fly.io. Not yet done, but could be periodically saved to S3-like storage.
Some posts that helped make that decision:

https://fly.io/blog/all-in-on-sqlite-litestream/

https://fly.io/blog/litestream-revamped/

https://kentcdodds.com/blog/i-migrated-from-a-postgres-cluster-to-distributed-sqlite-with-litefs

Other sources that helped apart from the Go documentation, are linked in the respective PRs.

# External packages/assets used
- Mattn Go SQLite driver: github.com/mattn/go-sqlite3
- Pico CSS framework: https://picocss.com/


# Database setup

- The app uses a SQLite file at `litefs/sq.db`. The folder is created on start if it doesn't exist.
- On first start, the app creates the tables and seeds 3 authors (Alpha, Bravo, Charlie and 3 posts.
- Each author's password comes from an environment variable: ALPHA_PW, BRAVO_PW and CHARLIE_PW. Set them locally (see Development) or as e.g. Fly.io secrets.
- To reset the data, stop the app, delete `litefs/sq.db`, and start it again.
- Tables: `authors`, `posts`, `votes`. Indexes: `posts_author_idx`, `votes_post_idx`. See the [ER model](ER-MODEL.md).
- Use cases and their status: [Use cases](USE-CASES.md).

## Data

A fresh database holds 3 authors, 3 posts, and 0 votes. The fixed seed values are filled in `Fill` in `db/db.go`. The votes table starts empty, so the many-to-many relationship is shown by the schema, not by seed data.


# Security
- See [Threat Model](THREAT-MODEL.md)
- And [Security Measures](SECURITY-MEASURES.md)

# Development
Requires
  - Go >= 1.27.4

Then
- Clone repo
- Run it with `set -a; source .env; set +a; WIPE_DB=1 go run main.go` if you want to set the local password via environment variables , then open http://localhost:8081
- Run the tests: `go test ./...`

For deployment on fly.io
- use their CLI
- create 3 persistent volumes for a persistent sqlite database, mount them as `litefs` folder
- read their guides for LiteFS and deployment in general
- can use the repos `fly-deploy.yml`, `fly.toml`, `litefs.yml` and LiteFS specific `Dockerfile-litefs` to see what you have to adjust
- set secrets for the encryption key and for the user passwords


# Deployed:
- On fly.io
https://sicheong.fly.dev/
- On render.com
https://si-cheong.onrender.com/
- On Google Cloud Computing (GCP)
Deployed in the past on GCP's Google Kubernetes Engine (GKE)

# fly.io Architecture (NRT, FRA, DFW)

This diagram shows how the `sicheong` Go app is built from GitHub and deployed to fly.io. One LiteFS primary runs in Tokyo (`nrt`), and replicas run in Frankfurt (`fra`) and Dallas (`dfw`). Each region has its own machine and its own `litefs` volume. Writes go to the primary, and reads are served locally in each region.

```mermaid
flowchart LR
    Developer[Developer]
    GH[Github riraum/sicheong master]
    GHA[GitHub Actions fly-deploy.yml]
    User[User]

    subgraph FLY[fly.io app: sicheong]
        Builder[Remote builder Dockerfile-litefs]
        Registry[Fly image registry]
        Consul[Consul lease litefs/sicheong]

        subgraph NRT[nrt Tokyo - primary]
            M1[Machine LiteFS proxy 8080 and app 8081]
            V1[(Volume litefs at /var/lib/litefs)]
        end

        subgraph FRA[fra Frankfurt - replica]
            M2[Machine LiteFS proxy 8080 and app 8081]
            V2[(Volume litefs at /var/lib/litefs)]
        end

        subgraph DFW[dfw Dallas - replica]
            M3[Machine LiteFS proxy 8080 and app 8081]
            V3[(Volume litefs at /var/lib/litefs)]
        end
    end

    Developer -->|pull request merged to master| GH
    GH -->|push to master| GHA
    GHA -->|flyctl deploy --remote-only| Builder
    Builder --> Registry
    Registry -->|pull image| M1
    Registry -->|pull image| M2
    Registry -->|pull image| M3

    User -->|HTTPS sicheong.fly.dev| M2
    User -->|HTTPS sicheong.fly.dev| M3
    User -->|HTTPS sicheong.fly.dev| M1

    M2 -->|writes forwarded| M1
    M3 -->|writes forwarded| M1
    M1 -->|WAL replication| M2
    M1 -->|WAL replication| M3

    M1 <-->|leader lease| Consul
    M2 <-->|lease check| Consul
    M3 <-->|lease check| Consul

    M1 --- V1
    M2 --- V2
    M3 --- V3
```

## Components

| Component | Location | Role |
| --- | --- | --- |
| Developer | External | Opens a pull request. Merging it into `master` triggers the deploy |
| Github | External | Hosts `riraum/sicheong`, including `Dockerfile-litefs`, `litefs.yml`, `fly.toml` and the workflow |
| GitHub Actions (fly-deploy.yml) | External | Runs `flyctl deploy --remote-only` on each push to `master` |
| Remote builder | fly.io | Builds the image from `Dockerfile-litefs` (Go binary plus LiteFS 0.5) |
| Fly image registry | fly.io | Stores the built image that every regional machine pulls |
| Consul lease | fly.io | Holds the LiteFS primary lease (`litefs/sicheong` key) |
| Machine, nrt | Tokyo | Primary: accepts writes and replicates the SQLite file to the replicas |
| Machine, fra | Frankfurt | Replica: serves reads locally and forwards writes to the primary |
| Machine, dfw | Dallas | Replica: serves reads locally and forwards writes to the primary |
| Volume `litefs`, nrt | Tokyo | Persistent disk at `/var/lib/litefs` for the primary's LiteFS data |
| Volume `litefs`, fra | Frankfurt | Persistent disk at `/var/lib/litefs` for the Frankfurt replica |
| Volume `litefs`, dfw | Dallas | Persistent disk at `/var/lib/litefs` for the Dallas replica |
| User | External | Reaches the app at `sicheong.fly.dev` through the fly.io edge |

## Flows

**Build and deploy flow (automated)** 
1. The developer opens a pull request on Github and merges it into `master`.
2. The merge triggers the GitHub Actions workflow `fly-deploy.yml`, which runs `flyctl deploy --remote-only`.
3. The fly.io remote builder builds the image from `Dockerfile-litefs` and pushes it to the Fly registry.
4. Each regional machine (nrt, fra, dfw) pulls the same image and starts LiteFS, which serves the SQLite file at `litefs/sq.db`.


**Build and deploy flow (manual)** 
1. The developer runs the fly.io CLI with `deploy` deploys to fly.io infra.
2. The fly.io CLI builds the image from `Dockerfile-litefs` and uploads it to fly.io.
3. Each regional machine (nrt, fra, dfw) in the app group (if previously created manually) gets the same image and starts LiteFS, which serves the SQLite file at `litefs/sq.db`.


**Read flow**
1. A user request reaches the nearest region.
2. The LiteFS proxy on port 8080 forwards it to the app on port 8081.
3. Reads come from the local replica in that region.

**Write flow**
1. A write from FRA or DFW reaches the local LiteFS proxy.
2. The proxy forwards the write to the primary in NRT.
3. The primary commits the transaction and replicates it to the FRA and DFW replicas.


## Scaling
Fly.io does horizontal scaling, both manual and automatic, [see.](https://docs.fly.io/launch/scale-count)
I did play around with scaling and then set it to 1 machine per region and left it there, to reduce the risk of having to pay fees.


# GCP GKE Architecture

This diagram shows how the `sicheong` Go app is built from GitHub, pushed to Artifact Registry, and deployed to a GKE cluster in `asia-northeast3`. The deployment workflow runs `kubectl apply` itself, so manual kubectl is optional for ad hoc changes.

```mermaid
flowchart LR
    Developer[Developer]
    GH[Github sicheong]
    GHA[GitHub Actions gke-gh-deploy.yml]
    User[User]

    subgraph GCP[GCP]
        AR[Artifact Registry sicheong-repo]

        subgraph GKE[GKE Cluster sicheong-cluster]
            subgraph CP[Control Plane]
                API[API Server]
            end

            subgraph NODES[Nodes]
                Pod1[Pod]
                Pod2[Pod]
                Pod3[Pod]
            end

            SVC[Service]
            LB[Load Balancer]
        end
    end

    Developer -->|git push| GH
    GH -->|push triggers workflow| GHA
    GHA -->|docker push image tagged with commit SHA| AR
    GHA -->|kustomize build and kubectl apply| API
    Developer -.->|optional manual kubectl| API
    API -->|schedules Pods| NODES
    AR -->|pull image| NODES
    NODES --> SVC
    SVC --> LB
    LB --> User
```

## Components


| Component                          | Layer               | Role                                                                                     |
| ---------------------------------- | ------------------- | ---------------------------------------------------------------------------------------- |
| Developer                          | External            | Pushes code to Github. Can also run kubectl by hand for ad hoc changes                   |
| Github                             | Source control      | Hosts the application source, `deployment.yaml`, `service.yaml` and `kustomization.yaml` |
| GitHub Actions (gke-gh-deploy.yml) | CI/CD               | Builds the image, pushes it to Artifact Registry, and deploys to GKE                     |
| Artifact Registry                  | GCP                 | Stores the container images, tagged with the commit SHA                                  |
| Control Plane                      | GKE                 | Manages cluster state and scheduling                                                     |
| API Server                         | GKE (Control Plane) | Receives the deploy from the workflow (or kubectl) and records the desired state         |
| Nodes                              | GKE                 | Worker machines that run the Pods and pull images from Artifact Registry                 |
| Pod                                | GKE (Nodes)         | Running instances of the application container                                           |
| Service                            | GKE                 | Gives the Pods a stable address and distributes traffic among them                       |
| Load Balancer                      | GCP / GKE           | Exposes the Service to the internet with a public IP                                     |
| User                               | External            | End user who accesses the application through the Load Balancer                          |


## Flows

**Deployment flow (automated)**

1. The developer pushes to Github. The workflow `gke-gh-deploy.yml` triggers on any push, not only to `master`.
2. The workflow authenticates to Google Cloud and builds the Docker image.
3. The workflow pushes the image to Artifact Registry, tagged with the commit SHA.
4. The workflow runs kustomize and `kubectl apply` against the cluster, and waits for `kubectl rollout status`.
5. The API Server schedules Pods onto the Nodes, and the Nodes pull the image from Artifact Registry.

**Manual deployment flow (optional)**

1. The developer runs kubectl, which sends the desired state to the API Server.
2. The steps after that are the same as above.

**Request flow**

1. A user sends a request to the public IP of the Load Balancer.
2. The Load Balancer forwards traffic to the Service.
3. The Service routes the request to one of the Pods on the Nodes.

## Scaling
I did also play with GKE scaling, first manual scaling of nodes in the cluster, by directly specifying the numbers, to then see GKE spinning up or shutting nodes down as specified.
Later with autoscaling, to then have the spinning up or shutting down nodes done based on load.

## Notes

- **Workflow status:** the workflow is currently inactive, so the flow above describes how it runs when enabled.
