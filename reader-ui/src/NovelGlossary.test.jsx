import React from 'react';
import { render, screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import NovelGlossary from './NovelGlossary';
import { adminFetch } from './adminApi';

vi.mock('./adminApi', () => ({
  adminFetch: vi.fn(),
}));

function jsonResponse(data) {
  return {
    ok: true,
    json: async () => data,
  };
}

describe('NovelGlossary special-character matching', () => {
  beforeEach(() => {
    adminFetch.mockReset();
    localStorage.setItem('adminNovelId', 'novel-1');
    vi.stubGlobal('fetch', vi.fn().mockResolvedValue(jsonResponse([
      { id: 'novel-1', title_english: 'Novel One' },
    ])));
    vi.stubGlobal('confirm', vi.fn().mockReturnValue(true));
    vi.stubGlobal('alert', vi.fn());
  });

  it('highlights literal special-character terms without regex errors', async () => {
    adminFetch
      .mockResolvedValueOnce(jsonResponse([
        {
          id: 'term-1',
          source_term: '特殊词',
          translated_term: 'Hero (A)+',
          notes: '',
          status: 'approved',
        },
      ]))
      .mockResolvedValueOnce({ ok: true })
      .mockResolvedValueOnce(jsonResponse([
        {
          id: 'chunk-1',
          chapter_id: 'chapter-1',
          chapter_number: 1,
          chapter_title: 'One',
          chunk_order: 1,
          context_text: '',
          translated_text: 'The Hero (A)+ arrives.',
        },
      ]));

    render(<NovelGlossary />);

    const user = userEvent.setup();
    const translationInput = await screen.findByDisplayValue('Hero (A)+');
    await user.clear(translationInput);
    await user.type(translationInput, 'Hero Revised');
    await user.click(screen.getByRole('button', { name: 'Save Edits' }));

    expect(await screen.findByText(/Occurrences Found:\s*1/i)).toBeInTheDocument();
    expect(screen.getByText('Hero (A)+', { selector: 'mark' })).toBeInTheDocument();
  });
});
