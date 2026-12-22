# ---- build stage: compile TS + bundle with Vite ----
FROM node:24-alpine AS build
WORKDIR /src

# Lockfile-first for layer caching (same trick as go.mod in the API image).
COPY package.json package-lock.json ./
RUN npm ci

COPY . .
RUN npm run build

# ---- final stage: nginx serves the static files and proxies /api ----
FROM nginx:1.29-alpine
COPY --from=build /src/dist /usr/share/nginx/html

# A template, filled in when the container starts (PLAN_KUBERNETES K3). The
# image's entrypoint turns every *.template in /etc/nginx/templates into a
# file of the same name, minus .template, in /etc/nginx/conf.d.
COPY nginx.conf.template /etc/nginx/templates/default.conf.template
# NGINX_ENTRYPOINT_LOCAL_RESOLVERS: copy the nameservers of the container's
#   own /etc/resolv.conf into NGINX_LOCAL_RESOLVERS before the template is
#   filled in. One image then works on Docker's network and in a cluster.
# MB_API_HOST: right for Compose; Kubernetes overrides it
#   (deploy/k8s/base/web.yaml).
# NGINX_ENVSUBST_FILTER: replace only these two names. Without a filter,
#   every environment variable would be replaced, and Kubernetes adds one
#   per Service in the namespace (API_PORT, WEB_SERVICE_HOST, …).
ENV NGINX_ENTRYPOINT_LOCAL_RESOLVERS=1 \
    MB_API_HOST=api \
    NGINX_ENVSUBST_FILTER="^MB_API_HOST|^NGINX_LOCAL_RESOLVERS"
EXPOSE 80
