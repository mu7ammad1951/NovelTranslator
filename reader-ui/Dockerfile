FROM node:20-alpine

WORKDIR /app

# Cache dependency install
COPY package.json package-lock.json ./
RUN npm ci

# Copy source
COPY . .

EXPOSE 5173

# --host binds to 0.0.0.0 so the container port is accessible externally
CMD ["npm", "run", "dev", "--", "--host"]
