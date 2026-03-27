import React, { useState } from 'react';
import { AuthContext } from './auth-context';

const USER_STORAGE_KEY = 'user';
const TOKEN_STORAGE_KEY = 'token';

function parseStoredJSON(value) {
  if (!value) {
    return null;
  }

  try {
    return JSON.parse(value);
  } catch {
    return null;
  }
}

function readStoredAuth() {
  if (typeof window === 'undefined') {
    return { user: null, token: null };
  }

  const rawUser = window.localStorage.getItem(USER_STORAGE_KEY);
  const rawToken = window.localStorage.getItem(TOKEN_STORAGE_KEY);
  const parsedUser = parseStoredJSON(rawUser);

  if (parsedUser && typeof parsedUser === 'object' && parsedUser.user && typeof parsedUser.user === 'object') {
    return {
      user: parsedUser.user,
      token: rawToken || parsedUser.token || null,
    };
  }

  return {
    user: parsedUser && typeof parsedUser === 'object' ? parsedUser : null,
    token: rawToken || null,
  };
}

function normalizeAuthPayload(authData) {
  if (!authData || typeof authData !== 'object') {
    return { user: null, token: null };
  }

  if (authData.user && typeof authData.user === 'object') {
    return {
      user: authData.user,
      token: typeof authData.token === 'string' && authData.token.trim() ? authData.token : null,
    };
  }

  return {
    user: authData,
    token: typeof authData.token === 'string' && authData.token.trim() ? authData.token : null,
  };
}

function persistAuth(user, token) {
  if (typeof window === 'undefined') {
    return;
  }

  if (user) {
    window.localStorage.setItem(USER_STORAGE_KEY, JSON.stringify(user));
  } else {
    window.localStorage.removeItem(USER_STORAGE_KEY);
  }

  if (token) {
    window.localStorage.setItem(TOKEN_STORAGE_KEY, token);
  } else {
    window.localStorage.removeItem(TOKEN_STORAGE_KEY);
  }
}

export const AuthProvider = ({ children }) => {
  const [user, setUser] = useState(() => readStoredAuth().user);
  const [token, setToken] = useState(() => readStoredAuth().token);

  const login = (authData) => {
    const normalized = normalizeAuthPayload(authData);
    persistAuth(normalized.user, normalized.token);
    setUser(normalized.user);
    setToken(normalized.token);
  };

  const logout = () => {
    persistAuth(null, null);
    setUser(null);
    setToken(null);
  };

  return (
    <AuthContext.Provider value={{ user, token, login, logout, loading: false }}>
      {children}
    </AuthContext.Provider>
  );
};
