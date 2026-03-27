export function getStoredToken() {
  try {
    const storedToken = localStorage.getItem('token')
    if (storedToken) {
      return storedToken
    }

    const userStr = localStorage.getItem('user')
    if (!userStr) {
      return null
    }

    const parsedUser = JSON.parse(userStr)
    if (parsedUser?.token) {
      return parsedUser.token
    }
  } catch {
    return null
  }

  return null
}

export function adminFetch(url, options = {}) {
  const token = getStoredToken()
  const headers = new Headers(options.headers || {})
  const hasBody = options.body !== undefined && options.body !== null
  const isFormData = typeof FormData !== 'undefined' && options.body instanceof FormData

  if (hasBody && !isFormData && !headers.has('Content-Type')) {
    headers.set('Content-Type', 'application/json')
  }

  if (token) {
    headers.set('Authorization', `Bearer ${token}`)
  }

  return fetch(url, {
    ...options,
    headers,
  })
}
