{
  const constants = { O_RDONLY: 0, O_WRONLY: 1, O_RDWR: 2, O_CREAT: 64, O_EXCL: 128, O_TRUNC: 512, O_APPEND: 1024, O_DIRECTORY: 65536 };
  const nodes = new Map([['/', { dir: true, data: new Uint8Array() }]]);
  const open = new Map();
  let last = 100;

  const at = (path) => {
    const parts = [];
    for (const part of path.split('/')) {
      if (part === '..') parts.pop();
      else if (part && part !== '.') parts.push(part);
    }
    return `/${parts.join('/')}`;
  };
  const failed = (code) => Object.assign(new Error(code), { code });
  const answer = (callback, work) => {
    let result;
    try {
      result = work();
    } catch (error) {
      callback(error);
      return;
    }
    callback(null, result);
  };
  const find = (path) => {
    const node = nodes.get(at(path));
    if (!node) throw failed('ENOENT');
    return node;
  };
  const parent = (path) => {
    const node = nodes.get(at(`${path}/..`));
    if (!node?.dir) throw failed('ENOENT');
  };
  const stat = (node) => ({
    dev: 0, ino: 0, mode: node.dir ? 0o40755 : 0o100644, nlink: 1, uid: 0, gid: 0, rdev: 0,
    size: node.data.length, blksize: 4096, blocks: 0, atimeMs: 0, mtimeMs: 0, ctimeMs: 0,
    isDirectory: () => Boolean(node.dir),
  });
  const remove = (path, dir) => {
    if (Boolean(find(path).dir) !== dir) throw failed(dir ? 'ENOTDIR' : 'EISDIR');
    nodes.delete(at(path));
  };
  const done = (callback) => callback(null);

  globalThis.fs = {
    constants,
    writeSync(fd, bytes) {
      console.error(new TextDecoder().decode(bytes));
      return bytes.length;
    },
    write(fd, buffer, offset, length, position, callback) {
      answer(callback, () => {
        const bytes = buffer.subarray(offset, offset + length);
        const file = open.get(fd);
        if (!file) return this.writeSync(fd, bytes);
        const start = position ?? file.position;
        const next = new Uint8Array(Math.max(file.node.data.length, start + length));
        next.set(file.node.data);
        next.set(bytes, start);
        file.node.data = next;
        if (position === null) file.position += length;
        return length;
      });
    },
    read(fd, buffer, offset, length, position, callback) {
      answer(callback, () => {
        const file = open.get(fd);
        if (!file) return 0;
        const start = position ?? file.position;
        const bytes = file.node.data.subarray(start, start + length);
        buffer.set(bytes, offset);
        if (position === null) file.position += bytes.length;
        return bytes.length;
      });
    },
    open(path, flags, mode, callback) {
      answer(callback, () => {
        if (!nodes.has(at(path))) {
          if (!(flags & constants.O_CREAT)) throw failed('ENOENT');
          parent(path);
          nodes.set(at(path), { data: new Uint8Array() });
        }
        const node = find(path);
        if (flags & constants.O_TRUNC) node.data = new Uint8Array();
        last += 1;
        open.set(last, { node, position: 0 });
        return last;
      });
    },
    close(fd, callback) { open.delete(fd); done(callback); },
    fstat(fd, callback) { answer(callback, () => stat(open.get(fd).node)); },
    stat(path, callback) { answer(callback, () => stat(find(path))); },
    lstat(path, callback) { answer(callback, () => stat(find(path))); },
    mkdir(path, mode, callback) {
      answer(callback, () => {
        if (nodes.has(at(path))) throw failed('EEXIST');
        parent(path);
        nodes.set(at(path), { dir: true, data: new Uint8Array() });
      });
    },
    readdir(path, callback) {
      answer(callback, () => {
        if (!find(path).dir) throw failed('ENOTDIR');
        const base = at(path) === '/' ? '/' : `${at(path)}/`;
        return [...nodes.keys()].filter((name) => name !== '/' && name.startsWith(base) && !name.slice(base.length).includes('/')).map((name) => name.slice(base.length));
      });
    },
    unlink(path, callback) { answer(callback, () => remove(path, false)); },
    rmdir(path, callback) { answer(callback, () => remove(path, true)); },
    fsync(fd, callback) { done(callback); },
    chmod(path, mode, callback) { done(callback); },
    fchmod(fd, mode, callback) { done(callback); },
  };
  globalThis.process = {
    getuid: () => -1, getgid: () => -1, geteuid: () => -1, getegid: () => -1, getgroups: () => [],
    pid: 1, ppid: 0, umask: () => 0, cwd: () => '/', chdir() {},
  };
}
