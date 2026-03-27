import React from 'react';
import { render, screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { MemoryRouter } from 'react-router-dom';
import { describe, expect, it, vi } from 'vitest';
import AdminApp from './AdminApp';
import { adminFetch } from './adminApi';
import { AuthContext } from './context/auth-context';

vi.mock('./GlossaryReview', () => ({
  default: () => <div>Glossary Review View</div>,
}));

vi.mock('./SweepFlags', () => ({
  default: () => <div>Sweep Flags View</div>,
}));

vi.mock('./AddNovel', () => ({
  default: () => <div>Add Novel View</div>,
}));

vi.mock('./NovelStatus', () => ({
  default: () => <div>Novel Status View</div>,
}));

vi.mock('./NovelGlossary', () => ({
  default: () => <div>Novel Glossary View</div>,
}));
vi.mock('./ChapterEditor', () => ({
  default: ({ chapterId }) => <div>Chapter Editor View:{chapterId}</div>,
}));

vi.mock('./SystemPrompt', () => ({
  default: () => <div>System Prompt View</div>,
}));

vi.mock('./SystemControl', () => ({
  default: () => <div>System Control</div>,
}));

vi.mock('./UserManagement', () => ({
  default: () => <div>User Management View</div>,
}));

function renderAdminApp(user, initialEntries = ['/admin']) {
  return render(
    <AuthContext.Provider
      value={{ user, token: 'jwt-token', login: vi.fn(), logout: vi.fn(), loading: false }}
    >
      <MemoryRouter initialEntries={initialEntries}>
        <AdminApp />
      </MemoryRouter>
    </AuthContext.Provider>,
  );
}

describe('adminFetch', () => {
  it('adds Authorization: Bearer <token> when a token exists', async () => {
    localStorage.setItem('token', 'jwt-token');

    const response = { ok: true };
    vi.stubGlobal('fetch', vi.fn().mockResolvedValue(response));

    await adminFetch('/api/admin/users', {
      method: 'PATCH',
      headers: { 'X-Test': '1' },
      body: JSON.stringify({ role: 'admin' }),
    });

    const [, options] = fetch.mock.calls[0];
    const headers = new Headers(options.headers);

    expect(headers.get('Authorization')).toBe('Bearer jwt-token');
    expect(headers.get('Content-Type')).toBe('application/json');
    expect(headers.get('X-Test')).toBe('1');
  });

  it('does not crash or attach a malformed Authorization header when the token is missing', async () => {
    const response = { ok: true };
    vi.stubGlobal('fetch', vi.fn().mockResolvedValue(response));

    await expect(adminFetch('/api/admin/users')).resolves.toBe(response);

    const [, options] = fetch.mock.calls[0];
    const headers = new Headers(options.headers);

    expect(headers.has('Authorization')).toBe(false);
  });
});

describe('AdminApp role-aware navigation', () => {
  it('admin user sees the Users nav entry', () => {
    renderAdminApp({ id: 1, username: 'admin', role: 'admin' });

    expect(screen.getByRole('button', { name: 'Users' })).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Add Novel' })).toBeInTheDocument();
    expect(screen.getByText('System Control')).toBeInTheDocument();
  });

  it('editor does not see the Users nav entry', () => {
    renderAdminApp({ id: 2, username: 'editor', role: 'editor' });

    expect(screen.queryByRole('button', { name: 'Users' })).not.toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Add Novel' })).not.toBeInTheDocument();
    expect(screen.queryByText('System Control')).not.toBeInTheDocument();
  });

  it('admin user can render the UserManagement view', async () => {
    renderAdminApp({ id: 1, username: 'admin', role: 'admin' });

    const user = userEvent.setup();
    await user.click(screen.getByRole('button', { name: 'Users' }));

    expect(screen.getByText('User Management View')).toBeInTheDocument();
  });

  it('renders the chapter editor on the dedicated chapter edit route', () => {
    renderAdminApp(
      { id: 2, username: 'editor', role: 'editor' },
      ['/admin/chapters/chapter-42/edit'],
    );

    expect(screen.getByText('Chapter Editor View:chapter-42')).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Novel Status' })).toHaveClass('bg-blue-600');
  });
});
