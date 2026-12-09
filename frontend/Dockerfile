FROM node:24-alpine AS builder

WORKDIR /app

COPY package.json package-lock.json* ./
RUN if [ -f package-lock.json ]; then npm ci; else npm install --no-audit --no-fund; fi

COPY . .

ARG VITE_API_URL=/api/v1
ENV VITE_API_URL=${VITE_API_URL}

RUN npm run build

FROM docker.angie.software/angie:1.12.6-alpine

RUN rm -rf /usr/share/angie/html/*

COPY --from=builder /app/dist /usr/share/angie/html
COPY default.conf /etc/angie/http.d/default.conf

EXPOSE 80
