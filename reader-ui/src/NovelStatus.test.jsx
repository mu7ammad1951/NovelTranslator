import React from 'react';
import { render, screen } from '@testing-library/react';
import { waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, describe, expect, it, vi } from 'vitest';
import NovelStatus from './NovelStatus';
import { AuthContext } from './context/auth-context';
import { adminFetch } from './adminApi';

vi.mock('./adminApi', () => ({
  adminFetch: vi.fn(),
}));

const novels = [{ id: 'novel-1', title_english: 'Novel One' }];

const statusPayload = {
  novel: {
    id: 'novel-1',
    title_english: 'Novel One',
    title_chinese: '小说一',
    status: 'ongoing',
    extract_glossary: true,
  },
  total_chapters: 2,
  pending_glossary: 4,
  open_sweeps: 1,
  status_counts: [
    { status: 'failed', count: 1 },
    { status: 'completed', count: 1 },
  ],
  chapters: [
    { id: 'chapter-1', chapter_number: 1, title: 'Failed Chapter', status: 'failed', error_log: 'boom' },
    { id: 'chapter-2', chapter_number: 2, title: 'Completed Chapter', status: 'completed', error_log: '' },
  ],
};

afterEach(() => {
  vi.restoreAllMocks();
  vi.unstubAllGlobals();
  adminFetch.mockReset();
  localStorage.clear();
});

function renderNovelStatus(role) {
  localStorage.setItem('adminNovelId', 'novel-1');

  vi.stubGlobal(
    'fetch',
    vi.fn().mockResolvedValue({
      ok: true,
      json: async () => novels,
    }),
  );

  adminFetch.mockResolvedValue({
    ok: true,
    json: async () => statusPayload,
  });

  return render(
    <MemoryRouter>
      <AuthContext.Provider
        value={{
          user: { id: 1, username: role, role },
          token: 'jwt-token',
          login: vi.fn(),
          logout: vi.fn(),
          loading: false,
        }}
      >
        <NovelStatus />
      </AuthContext.Provider>
    </MemoryRouter>,
  );
}

describe('NovelStatus role-aware controls', () => {
  it('editor does not see admin-only add/create/scrape or delete controls but still sees retry, retranslate, and edit', async () => {
    renderNovelStatus('editor');

    expect(await screen.findByRole('button', { name: 'Retry' })).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Retranslate' })).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Export EPUB' })).toBeInTheDocument();
    expect(screen.getAllByRole('button', { name: 'Edit' })).toHaveLength(2);

    expect(screen.queryByRole('button', { name: 'Delete Entire Novel' })).not.toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Run Consistency Sweep' })).not.toBeInTheDocument();
    expect(screen.queryByRole('button', { name: /Restart All Failed/i })).not.toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Submit Updates' })).not.toBeInTheDocument();
    expect(screen.queryByRole('button', { name: /Fire Auto-Import/i })).not.toBeInTheDocument();
    expect(screen.queryByLabelText('Extract Glossary Terms')).not.toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Delete' })).not.toBeInTheDocument();
  });

  it('admin sees delete/add/scrape controls and still sees retry, retranslate, and edit', async () => {
    renderNovelStatus('admin');

    expect(await screen.findByRole('button', { name: 'Retry' })).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Retranslate' })).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Export EPUB' })).toBeInTheDocument();
    expect(screen.getAllByRole('button', { name: 'Edit' })).toHaveLength(2);

    expect(screen.getByRole('button', { name: 'Delete Entire Novel' })).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Run Consistency Sweep' })).toBeInTheDocument();
    expect(screen.getByRole('button', { name: /Restart All Failed/i })).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Submit Updates' })).toBeInTheDocument();
    expect(screen.getByRole('button', { name: /Fire Auto-Import/i })).toBeInTheDocument();
    expect(screen.getByLabelText('Extract Glossary Terms')).toBeChecked();
    expect(screen.getAllByRole('button', { name: 'Delete' })).toHaveLength(2);

    await waitFor(() => {
      expect(adminFetch).toHaveBeenCalledWith('/api/admin/novels/novel-1/status');
    });
  });

  it('reader does not see the edit action', async () => {
    renderNovelStatus('reader');

    await screen.findByText('Completed Chapter');

    expect(screen.queryByRole('button', { name: 'Edit' })).not.toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Export EPUB' })).not.toBeInTheDocument();
  });

  it('starts an authenticated EPUB download for editor users', async () => {
    localStorage.setItem('adminNovelId', 'novel-1');

    vi.stubGlobal(
      'fetch',
      vi.fn().mockResolvedValue({
        ok: true,
        json: async () => novels,
      }),
    );

    let resolveExport;
    adminFetch
      .mockResolvedValueOnce({
        ok: true,
        json: async () => statusPayload,
      })
      .mockImplementationOnce(() => new Promise(resolve => {
        resolveExport = resolve;
      }));

    const createObjectURL = vi.fn(() => 'blob:epub-download');
    const revokeObjectURL = vi.fn();
    vi.stubGlobal('URL', {
      createObjectURL,
      revokeObjectURL,
    });

    const originalCreateElement = document.createElement.bind(document);
    let createdAnchor = null;
    vi.spyOn(document, 'createElement').mockImplementation((tagName) => {
      const element = originalCreateElement(tagName);
      if (tagName === 'a') {
        createdAnchor = element;
      }
      return element;
    });
    const clickSpy = vi.spyOn(HTMLAnchorElement.prototype, 'click').mockImplementation(() => {});

    render(
      <MemoryRouter>
        <AuthContext.Provider
          value={{
            user: { id: 2, username: 'editor', role: 'editor' },
            token: 'jwt-token',
            login: vi.fn(),
            logout: vi.fn(),
            loading: false,
          }}
        >
          <NovelStatus />
        </AuthContext.Provider>
      </MemoryRouter>,
    );

    const user = userEvent.setup();
    const exportButton = await screen.findByRole('button', { name: 'Export EPUB' });
    const clickPromise = user.click(exportButton);

    await waitFor(() => {
      expect(screen.getByRole('button', { name: 'Exporting...' })).toBeDisabled();
    });

    resolveExport({
      ok: true,
      blob: async () => new Blob(['epub-bytes'], { type: 'application/epub+zip' }),
      headers: new Headers({ 'Content-Disposition': 'attachment; filename="novel-one.epub"' }),
    });

    await clickPromise;

    await waitFor(() => {
      expect(adminFetch).toHaveBeenNthCalledWith(2, '/api/admin/novels/novel-1/export/epub?include_glossary=true&include_title_page=true');
      expect(createObjectURL).toHaveBeenCalledTimes(1);
      expect(clickSpy).toHaveBeenCalledTimes(1);
      expect(createdAnchor?.download).toBe('novel-one.epub');
      expect(revokeObjectURL).toHaveBeenCalledWith('blob:epub-download');
    });
  });

  it('shows the backend error message when EPUB export fails', async () => {
    localStorage.setItem('adminNovelId', 'novel-1');

    vi.stubGlobal(
      'fetch',
      vi.fn().mockResolvedValue({
        ok: true,
        json: async () => novels,
      }),
    );

    adminFetch
      .mockResolvedValueOnce({
        ok: true,
        json: async () => statusPayload,
      })
      .mockResolvedValueOnce({
        ok: false,
        text: async () => 'Novel has no completed chapters to export',
      });

    render(
      <MemoryRouter>
        <AuthContext.Provider
          value={{
            user: { id: 1, username: 'admin', role: 'admin' },
            token: 'jwt-token',
            login: vi.fn(),
            logout: vi.fn(),
            loading: false,
          }}
        >
          <NovelStatus />
        </AuthContext.Provider>
      </MemoryRouter>,
    );

    const user = userEvent.setup();
    await user.click(await screen.findByRole('button', { name: 'Export EPUB' }));

    expect(await screen.findByText('Novel has no completed chapters to export')).toBeInTheDocument();
  });
});
