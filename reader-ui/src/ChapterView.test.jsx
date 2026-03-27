import React from 'react';
import { render, screen } from '@testing-library/react';
import { MemoryRouter, Route, Routes } from 'react-router-dom';
import { describe, expect, it, vi } from 'vitest';
import ChapterView from './ChapterView';

function renderChapterViewWithContent(content) {
  window.scrollTo = vi.fn();

  vi.stubGlobal(
    'fetch',
    vi.fn().mockResolvedValue({
      ok: true,
      json: async () => ({
        chapter: {
          id: 'chapter-1',
          chapter_number: 1,
          title: 'System Panel Chapter',
        },
        novel_id: 'novel-1',
        content,
        prev_chapter_id: null,
        next_chapter_id: null,
      }),
    }),
  );

  return render(
    <MemoryRouter initialEntries={['/chapters/chapter-1']}>
      <Routes>
        <Route
          path="/chapters/:id"
          element={<ChapterView dark={false} setDark={vi.fn()} />}
        />
      </Routes>
    </MemoryRouter>,
  );
}

describe('ChapterView markdown rendering', () => {
  it('wraps code blocks so long system panel lines do not overflow', async () => {
    renderChapterViewWithContent('```text\n[System]\nA_very_long_system_panel_line_without_spaces_that_should_wrap_inside_the_reader_instead_of_overflowing_the_layout\n```');

    const codeText = await screen.findByText(/A_very_long_system_panel_line_without_spaces/);
    const pre = codeText.closest('pre');
    const code = codeText.closest('code');

    expect(pre).toHaveClass('whitespace-pre-wrap');
    expect(pre).toHaveClass('break-words');
    expect(code).toHaveClass('whitespace-pre-wrap');
    expect(code).toHaveClass('break-words');
  });
});
