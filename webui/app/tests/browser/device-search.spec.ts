// SPDX-License-Identifier: AGPL-3.0-or-later
import { expect, test } from '@playwright/test';
import { mockAPI } from './fixtures';
import { mergeSearchResults } from '../../src/lib/search-results';
import { emptySearchCapabilities } from '../../src/lib/search-schema';
import type { SearchResult, SemanticHit } from '../../src/lib/search';

function result(id: string, url: string, device?: string): SearchResult {
  return { id, url, title: id, domain: 'example.com', device };
}

const documents = [
  result('1', 'https://example.com/beta', 'Beta'),
  result('2', 'https://example.com/alpha', 'Alpha'),
  result('4', 'https://example.com/unnamed'),
];
const semanticHits: SemanticHit[] = [
  {
    doc_id: '3',
    similarity: 0.8,
    document: result('3', 'https://example.com/gamma', 'Aardvark'),
  },
];

test('device sorting orders semantic results and places missing names last', () => {
  const ascending = mergeSearchResults(documents, semanticHits, {
    semanticEnabled: true,
    weight: 0.5,
    sort: 'device',
  });
  expect(ascending.map((item) => item.url)).toEqual([
    'https://example.com/gamma',
    'https://example.com/alpha',
    'https://example.com/beta',
    'https://example.com/unnamed',
  ]);

  const descending = mergeSearchResults(documents, semanticHits, {
    semanticEnabled: true,
    weight: 0.5,
    sort: '-device',
  });
  expect(descending.map((item) => item.url)).toEqual([
    'https://example.com/beta',
    'https://example.com/alpha',
    'https://example.com/gamma',
    'https://example.com/unnamed',
  ]);
});

test('the device badge adds a quoted device filter', async ({ page }) => {
  const capabilities = emptySearchCapabilities();
  capabilities.version = 6;
  capabilities.fields = [
    {
      name: 'device',
      label: 'Device',
      description: 'Filter by submitting device',
      kind: 'keyword',
      facet: 'device',
    },
  ];
  capabilities.facets = [
    {
      name: 'device',
      label: 'Devices',
      queryField: 'device',
      kind: 'terms',
      icon: 'monitor',
      defaultSize: 10,
    },
  ];
  capabilities.sort = {
    field: 'sort',
    label: 'Sort',
    description: '',
    options: [
      { value: 'device', label: 'Device', visible: true },
      { value: '-device', label: 'Device descending', visible: true },
    ],
  };

  await mockAPI(page, { device: 'Work laptop', config: { search: capabilities } });
  await page.goto('/');

  const badge = page.getByRole('button', { name: 'Filter by device Work laptop' });
  await expect(badge).toBeVisible();
  await badge.click();
  await expect(page.getByRole('searchbox')).toHaveValue('device:"Work laptop"');
});
