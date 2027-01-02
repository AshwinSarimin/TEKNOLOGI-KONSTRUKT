import { describe, expect, it } from 'vitest';
import { azureName, sha256Hex } from './azureName';

describe('sha256Hex', () => {
  it('matches the standard test vectors', () => {
    expect(sha256Hex('')).toBe('e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855');
    expect(sha256Hex('abc')).toBe('ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad');
    // 56 bytes: the padding spills into a second block.
    expect(sha256Hex('abcdbcdecdefdefgefghfghighijhijkijkljklmklmnlmnomnopnopq')).toBe(
      '248d6a61d20638b8e5c026930c3e6039a33ce45964ff2167f6ecedd419db06c1',
    );
  });

  it('hashes non-ASCII text as UTF-8', () => {
    // Python: hashlib.sha256("é".encode()).hexdigest()
    expect(sha256Hex('é')).toBe('4a99557e4033c3539de2eb65472017cad5f9557f7a0625a09f1c3f6e2ba69c4c');
  });
});

describe('azureName', () => {
  // Real names from the live end-to-end test of 2026-12-26 (Azure portal and
  // `az storage account show`).
  it('gives the Key Vault name that Azure got', () => {
    expect(azureName('keyvault', 'vaultdemo', 'dev')).toBe('kvvaultdemodev7e0db408a9');
  });

  it('gives the Storage Account name that Azure got', () => {
    expect(azureName('storage', 'sademo', 'dev')).toBe('teksademodev0dc507e593sa');
  });

  // Expected values computed independently with Python's hashlib from the same
  // rule as azure_name.go.
  it('cuts and cleans a long application name like the pipeline does', () => {
    expect(azureName('keyvault', 'a-very-long-team-name', 'tst')).toBe('kvaverylongtst504e8c8ed1');
    expect(azureName('keyvault', 'verylongteamname', 'dev')).toBe('kvverylongtdev0200c14ce3');
    expect(azureName('storage', 'verylongteamname', 'dev')).toBe('tekverylodev0488fc0181sa');
  });

  it('differs per environment and per kind', () => {
    expect(azureName('keyvault', 'orders', 'dev')).toBe('kvordersdev19cadf44ba');
    expect(azureName('keyvault', 'orders', 'tst')).toBe('kvorderstste78499aa55');
    expect(azureName('storage', 'orders', 'dev')).toBe('tekordersdevb544c21ecdsa');
  });

  it('stays within the 24 characters Azure allows for the longest input', () => {
    expect(azureName('keyvault', 'a'.repeat(20), 'prd').length).toBeLessThanOrEqual(24);
    expect(azureName('storage', 'a'.repeat(20), 'prd').length).toBeLessThanOrEqual(24);
  });
});
