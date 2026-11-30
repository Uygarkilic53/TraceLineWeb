# ==============================================================================
# Traceline Frontend Dockerfile (Multi-stage Vue 3 + Nginx)
# Build context: repository root (uses root npm workspace package-lock.json)
# ==============================================================================

# Stage 1: Build Vue 3 + TypeScript SPA
FROM node:22-alpine AS builder

WORKDIR /app

# Install workspace dependencies
COPY package.json package-lock.json ./
COPY frontend/package.json ./frontend/
RUN npm ci

# Copy frontend source files
COPY frontend/ ./frontend/

# Build production distribution
RUN npm --workspace=frontend run build

# Stage 2: Serve with production-tuned Nginx
FROM nginx:1.27-alpine AS runner

# Remove default nginx html and configs
RUN rm -rf /usr/share/nginx/html/* /etc/nginx/conf.d/*

# Copy custom Nginx configuration
COPY frontend/nginx.conf /etc/nginx/conf.d/default.conf

# Copy compiled frontend assets from builder stage
COPY --from=builder /app/frontend/dist /usr/share/nginx/html

EXPOSE 80

CMD ["nginx", "-g", "daemon off;"]
